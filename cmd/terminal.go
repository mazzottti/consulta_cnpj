package cmd

import (
	"fmt"
	"time"
)

// Cores ANSI — usadas direto, sem dependência externa.
const (
	corReset   = "\033[0m"
	corCiano   = "\033[36m"
	corCinza   = "\033[90m"
	corBranco  = "\033[97m"
	corVerde   = "\033[32m"
	corAmarelo = "\033[33m"
	corVermelho = "\033[31m"
	negrito    = "\033[1m"
)

func ImprimirCabecalho() {
	fmt.Println()
	fmt.Printf("%s  ┌─ CONSULTA CNPJ ─────────────────────────── v1.0 ──┐%s\n", corCiano, corReset)
	fmt.Printf("%s  │%s                    by Mazzotti                    %s│%s\n", corCiano, corBranco, corCiano, corReset)
	fmt.Printf("%s  ├───────────────────────────────────────────────────┤%s\n", corCiano, corReset)
	fmt.Printf("%s  │%s         Dados oficiais da Receita Federal         %s│%s\n", corCiano, corBranco, corCiano, corReset)
	fmt.Printf("%s  └───────────────────────────────────────────────────┘%s\n", corCiano, corReset)
	fmt.Println()
}

func ImprimirAjuda() {
	fmt.Printf("%sUso:%s consulta_cnpj -i <entrada.csv> -o <saida.csv> [flags]\n\n", negrito, corReset)

	fmt.Printf("%sEntrada:%s\n", negrito, corReset)
	fmt.Println("  O CSV deve ter uma coluna chamada \"cnpj\" (case-insensitive, qualquer")
	fmt.Println("  posição). Aceita com ou sem formatação (00.000.000/0000-00 ou só números).")
	fmt.Println()
	fmt.Printf("  %sExemplo:%s\n", corCinza, corReset)
	fmt.Printf("  %s  id,nome,cnpj%s\n", corCinza, corReset)
	fmt.Printf("  %s  1,Empresa A,00.394.460/0001-41%s\n", corCinza, corReset)
	fmt.Println()

	fmt.Printf("%sFlags:%s\n", negrito, corReset)
	fmt.Printf("  %s-i%s   string   arquivo CSV de entrada       %s(obrigatório)%s\n", corCiano, corReset, corVermelho, corReset)
	fmt.Printf("  %s-o%s   string   arquivo CSV de saída         %s(obrigatório)%s\n", corCiano, corReset, corVermelho, corReset)
	fmt.Printf("  %s-s%s   string   separador do CSV             %s(padrão: ,)%s\n", corCiano, corReset, corCinza, corReset)
	fmt.Printf("  %s-w%s   int      consultas paralelas          %s(padrão: 3)%s\n", corCiano, corReset, corCinza, corReset)
	fmt.Printf("  %s-r%s   float    requisições/segundo          %s(padrão: 1.0)%s\n", corCiano, corReset, corCinza, corReset)
	fmt.Printf("  %s-t%s   int      tentativas por CNPJ          %s(padrão: 4)%s\n", corCiano, corReset, corCinza, corReset)
	fmt.Printf("  %s-c%s   string   filtra por categoria de CNAE  %s(ex: isp)%s\n", corCiano, corReset, corCinza, corReset)
	fmt.Printf("  %s-q%s            modo silencioso\n", corCiano, corReset)
	fmt.Printf("  %s-h%s            exibe esta ajuda\n", corCiano, corReset)
	fmt.Println()

	fmt.Printf("%sSaída:%s\n", negrito, corReset)
	fmt.Println("  <saida>.csv        — todos os registros")
	fmt.Println("  <saida>-erros.csv  — apenas os que falharam (cnpj + motivo)")
	fmt.Println()
}

func ImprimirErro(msg string) {
	fmt.Printf("\n  %s✗ %s%s\n\n", corVermelho, msg, corReset)
}

func ImprimirErroUso() {
	fmt.Printf("\n  %s✗ flags obrigatórias ausentes:%s -i <entrada.csv>  -o <saida.csv>\n", corVermelho, corReset)
	fmt.Printf("  %sDúvida? use -h para ver todas as opções.%s\n\n", corCinza, corReset)
}

// logLinha imprime uma linha de resultado no terminal.
// Suprimido quando -q está ativo.
func LogLinha(silencioso bool, inicio time.Time, cnpj, status string, duracao time.Duration) {
	if silencioso {
		return
	}

	ts := formatarTempo(time.Since(inicio))
	cnpjFmt := formatarCNPJ(cnpj)

	var statusFmt string
	switch status {
	case "OK":
		statusFmt = corVerde + "✓ OK" + corReset
	case "NAO_ENCONTRADO":
		statusFmt = corAmarelo + "✗ NAO_ENCONTRADO" + corReset
	default:
		statusFmt = corVermelho + "✗ ERRO" + corReset
	}

	fmt.Printf("  %s%s%s  %s%-22s%s  %-30s  %s%s%s\n",
		corCinza, ts, corReset,
		corBranco, cnpjFmt, corReset,
		statusFmt,
		corCinza, formatarDuracao(duracao), corReset,
	)
}

// imprimirProgresso é chamado a cada 5 minutos, bem separado dos logs.
func ImprimirProgresso(total, ok, naoEncontrado, erros int, inicio time.Time) {
	processados := ok + naoEncontrado + erros
	rps := float64(processados) / time.Since(inicio).Seconds()
	eta := calcularETA(total, processados, time.Since(inicio))

	fmt.Println()
	fmt.Printf("  %s────────────────────────────────────────────────────%s\n", corCinza, corReset)
	fmt.Printf("  %sProgresso:%s %d/%d  •  %s✓ %d%s  %s◌ %d%s  %s✗ %d%s  •  %.1f req/s  •  ETA %s\n",
		negrito, corReset, processados, total,
		corVerde, ok, corReset,
		corAmarelo, naoEncontrado, corReset,
		corVermelho, erros, corReset,
		rps, eta,
	)
	fmt.Printf("  %s────────────────────────────────────────────────────%s\n", corCinza, corReset)
	fmt.Println()
}

// imprimirResumo é sempre exibido ao final, mesmo com -q.
func ImprimirResumo(total, ok, naoEncontrado, erros, filtrado int, categoria string, inicio time.Time, caminhoSaida, caminhoErros string) {
	fmt.Println()
	fmt.Printf("  %s────────────────────────────────────────────────────%s\n", corCinza, corReset)
	fmt.Printf("  %sConcluído em %s%s\n", negrito, formatarElapsed(time.Since(inicio)), corReset)
	fmt.Printf("  Total: %d  •  %s✓ OK: %d%s  •  %s◌ Não encontrado: %d%s  •  %s✗ Erro: %d%s\n",
		total,
		corVerde, ok, corReset,
		corAmarelo, naoEncontrado, corReset,
		corVermelho, erros, corReset,
	)
	if categoria != "" {
		gravados := ok - filtrado
		if gravados < 0 {
			gravados = 0
		}
		fmt.Printf("  Filtro: %s%s%s  •  %s%d corresponderam%s  •  %s%d ignorados%s\n",
			corCiano, categoria, corReset,
			corVerde, gravados, corReset,
			corCinza, filtrado, corReset,
		)
	}
	fmt.Printf("  Saída:  %s%s%s\n", corCiano, caminhoSaida, corReset)
	if erros > 0 {
		fmt.Printf("  Erros:  %s%s%s\n", corCiano, caminhoErros, corReset)
	}
	fmt.Printf("  %s────────────────────────────────────────────────────%s\n", corCinza, corReset)
	fmt.Println()
}

// -----------------------------------------------------------------------
// Helpers de formatação
// -----------------------------------------------------------------------

func formatarTempo(d time.Duration) string {
	return fmt.Sprintf("[%02d:%02d:%02d]",
		int(d.Hours()),
		int(d.Minutes())%60,
		int(d.Seconds())%60,
	)
}

func formatarDuracao(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func formatarElapsed(d time.Duration) string {
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm%02ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func calcularETA(total, processados int, decorrido time.Duration) string {
	if processados == 0 {
		return "calculando..."
	}
	restantes := total - processados
	if restantes <= 0 {
		return "concluindo..."
	}
	ritmo := float64(processados) / decorrido.Seconds()
	eta := time.Duration(float64(restantes)/ritmo) * time.Second
	return formatarElapsed(eta)
}
