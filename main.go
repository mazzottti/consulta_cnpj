package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"consulta_cnpj/cmd"
)

func main() {
	// Flags
	entrada    := flag.String("i", "", "")
	saida      := flag.String("o", "", "")
	separador  := flag.String("s", ",", "")
	workers    := flag.Int("w", 3, "")
	rps        := flag.Float64("r", 1.0, "")
	tentativas := flag.Int("t", 4, "")
	silencioso := flag.Bool("q", false, "")
	ajuda      := flag.Bool("h", false, "")
	categoria  := flag.String("c", "", "")

	flag.Usage = func() { cmd.ImprimirAjuda() }
	flag.Parse()

	cmd.ImprimirCabecalho()

	if *ajuda {
		cmd.ImprimirAjuda()
		os.Exit(0)
	}

	// Validações básicas antes de começar.
	if *entrada == "" || *saida == "" {
		cmd.ImprimirErroUso()
		os.Exit(1)
	}
	if _, err := os.Stat(*entrada); os.IsNotExist(err) {
		cmd.ImprimirErro(fmt.Sprintf("arquivo \"%s\" não encontrado", *entrada))
		os.Exit(1)
	}
	if *categoria != "" {
		if _, ok := cmd.CodigosDaCategoria(*categoria); !ok {
			cmd.ImprimirErro(fmt.Sprintf("categoria \"%s\" não existe — disponíveis: %s", *categoria, strings.Join(cmd.CategoriasDisponiveis(), ", ")))
			os.Exit(1)
		}
	}

	config := cmd.Configuracao{
		Entrada:    *entrada,
		Saida:      *saida,
		Workers:    *workers,
		RPS:        *rps,
		Tentativas: *tentativas,
		Separador:  []rune(*separador)[0],
		Silencioso: *silencioso,
		Categoria:  *categoria,
	}

	// Ctrl-C encerra com elegância.
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()

	if err := executar(ctx, config); err != nil {
		cmd.ImprimirErro(err.Error())
		os.Exit(1)
	}
}

func executar(ctx context.Context, cfg cmd.Configuracao) error {
	// Abre o CSV de entrada.
	arquivo, err := os.Open(cfg.Entrada)
	if err != nil {
		return fmt.Errorf("erro ao abrir entrada: %w", err)
	}
	defer arquivo.Close()

	leitor := csv.NewReader(arquivo)
	leitor.Comma = cfg.Separador
	leitor.FieldsPerRecord = -1
	leitor.TrimLeadingSpace = true

	// Lê o cabeçalho e encontra a coluna cnpj.
	cabecalho, err := leitor.Read()
	if err != nil {
		return fmt.Errorf("erro ao ler cabeçalho do CSV: %w", err)
	}
	colCNPJ := encontrarColunaCNPJ(cabecalho)
	if colCNPJ == -1 {
		return fmt.Errorf("coluna 'cnpj' não encontrada — verifique o cabeçalho do CSV")
	}

	// Conta total de linhas para o ETA (lê o arquivo inteiro uma vez).
	total := contarLinhas(cfg.Entrada, cfg.Separador)

	if !cfg.Silencioso {
		fmt.Printf("  Arquivo: %s  |  %d registros\n\n", cfg.Entrada, total)
	}

	// Carrega cache de descrições CNAE do IBGE (usado no fallback OpenCNPJ).
	if !cfg.Silencioso {
		fmt.Print("  Carregando tabela CNAE do IBGE... ")
	}
	cache, err := cmd.CarregarCacheCNAE(ctx)
	if err != nil {
		if !cfg.Silencioso {
			fmt.Println("aviso: falha — descrições do fallback ficarão em branco")
		}
		cache = cmd.CacheCNAE{}
	} else if !cfg.Silencioso {
		fmt.Printf("OK (%d subclasses)\n\n", len(cache))
	}

	// Prepara os arquivos de saída.
	escritor, err := cmd.NovoEscritor(cfg.Saida)
	if err != nil {
		return err
	}
	defer escritor.Fechar()

	// Rate limiter global — 1 token a cada (1/rps) segundos.
	intervalo := time.Duration(float64(time.Second) / cfg.RPS)
	limiter := time.NewTicker(intervalo)
	defer limiter.Stop()

	// Canal de tarefas → workers → resultados.
	tarefas   := make(chan cmd.Tarefa, cfg.Workers*4)
	resultados := make(chan cmd.Resultado, cfg.Workers*4)

	// Inicia os workers.
	var wg sync.WaitGroup
	for i := 0; i < cfg.Workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for tarefa := range tarefas {
				select {
				case <-ctx.Done():
					return
				case <-limiter.C:
				}
				res := cmd.ConsultarCNPJ(ctx, tarefa.CNPJ, cfg.Tentativas, cache)
				resultados <- res
			}
		}()
	}

	// Fecha resultados quando todos workers terminarem.
	go func() {
		wg.Wait()
		close(resultados)
	}()

	// Produtor: lê o CSV e envia tarefas para os workers.
	go func() {
		defer close(tarefas)
		for {
			linha, err := leitor.Read()
			if err == io.EOF {
				return
			}
			if err != nil || colCNPJ >= len(linha) {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case tarefas <- cmd.Tarefa{CNPJ: linha[colCNPJ]}:
			}
		}
	}()

	// Coletor: recebe resultados, grava arquivos e imprime no terminal.
	var (
		totalOK            atomic.Int64
		totalNaoEncontrado atomic.Int64
		totalErro          atomic.Int64
		totalFiltrado      atomic.Int64
		linhasGravadas     int
	)

	var codigosFiltro []string
	if cfg.Categoria != "" {
		codigosFiltro, _ = cmd.CodigosDaCategoria(cfg.Categoria)
	}

	inicio := time.Now()

	// Progresso a cada 5 minutos, separado dos logs de linha.
	tickProgresso := time.NewTicker(5 * time.Minute)
	defer tickProgresso.Stop()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-tickProgresso.C:
				cmd.ImprimirProgresso(
					total,
					int(totalOK.Load()),
					int(totalNaoEncontrado.Load()),
					int(totalErro.Load()),
					inicio,
				)
			}
		}
	}()

	for res := range resultados {
		switch res.Status {
		case "OK":
			totalOK.Add(1)
		case "NAO_ENCONTRADO":
			totalNaoEncontrado.Add(1)
		default:
			totalErro.Add(1)
		}

		cmd.LogLinha(cfg.Silencioso, inicio, res.CNPJ, res.Status, res.Duracao)

		// Aplica filtro de categoria — ignora empresas sem o CNAE.
		if len(codigosFiltro) > 0 && (res.Empresa == nil || !cmd.TemCNAE(res.Empresa, codigosFiltro)) {
			totalFiltrado.Add(1)
			continue
		}

		escritor.GravarResultado(res)
		if res.Erro != "" {
			escritor.GravarErro(res.CNPJ, res.Erro)
		}

		linhasGravadas++
		if linhasGravadas%500 == 0 {
			escritor.Flush()
		}
	}

	escritor.Flush()

	cmd.ImprimirResumo(
		int(totalOK.Load()+totalNaoEncontrado.Load()+totalErro.Load()),
		int(totalOK.Load()),
		int(totalNaoEncontrado.Load()),
		int(totalErro.Load()),
		int(totalFiltrado.Load()),
		cfg.Categoria,
		inicio,
		cfg.Saida,
		escritor.CaminhoErros,
	)

	return nil
}

// encontrarColunaCNPJ procura pela coluna "cnpj" no cabeçalho (case-insensitive).
func encontrarColunaCNPJ(cabecalho []string) int {
	for i, col := range cabecalho {
		if strings.EqualFold(strings.TrimSpace(col), "cnpj") {
			return i
		}
	}
	return -1
}

// contarLinhas lê o arquivo inteiro para saber quantas linhas de dados tem.
// Desconsidera o cabeçalho.
func contarLinhas(caminho string, sep rune) int {
	f, err := os.Open(caminho)
	if err != nil {
		return 0
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.Comma = sep
	r.FieldsPerRecord = -1

	count := -1 // -1 para descontar o cabeçalho
	for {
		_, err := r.Read()
		if err == io.EOF {
			break
		}
		count++
	}
	if count < 0 {
		return 0
	}
	return count
}
