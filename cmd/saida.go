package cmd

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var colunas = []string{
	"cnpj",
	"razao_social",
	"nome_fantasia",
	"descricao_situacao_cadastral",
	"cep",
	"uf",
	"municipio",
	"bairro",
	"logradouro",
	"numero",
	"complemento",
	"cnae_fiscal_codigo",
	"cnae_fiscal_descricao",
	"cnaes_secundarios",
	"consulta_status",
}

// Escritor mantém os dois arquivos abertos durante toda a execução.
type Escritor struct {
	csvResultado *csv.Writer
	csvErros     *csv.Writer
	arquivoRes   *os.File
	arquivoErr   *os.File
	CaminhoErros string
}

func NovoEscritor(caminhoSaida string) (*Escritor, error) {
	res, err := os.Create(caminhoSaida)
	if err != nil {
		return nil, fmt.Errorf("não foi possível criar %s: %w", caminhoSaida, err)
	}

	caminhoErros := nomeArquivoErros(caminhoSaida)
	errs, err := os.Create(caminhoErros)
	if err != nil {
		res.Close()
		return nil, fmt.Errorf("não foi possível criar %s: %w", caminhoErros, err)
	}

	e := &Escritor{
		csvResultado: csv.NewWriter(res),
		csvErros:     csv.NewWriter(errs),
		arquivoRes:   res,
		arquivoErr:   errs,
		CaminhoErros: caminhoErros,
	}

	// Escreve cabeçalhos.
	e.csvResultado.Write(colunas)
	e.csvErros.Write([]string{"cnpj", "erro"})

	return e, nil
}

func (e *Escritor) GravarResultado(r Resultado) {
	if r.Empresa == nil {
		e.csvResultado.Write([]string{
			formatarCNPJ(r.CNPJ), "", "", "", "", "", "", "", "", "", "", "", "", "", r.Status,
		})
		return
	}

	emp := r.Empresa
	e.csvResultado.Write([]string{
		formatarCNPJ(emp.CNPJ),
		emp.RazaoSocial,
		emp.NomeFantasia,
		emp.Situacao,
		emp.CEP,
		emp.UF,
		emp.Municipio,
		emp.Bairro,
		emp.Logradouro,
		emp.Numero,
		emp.Complemento,
		emp.CNAEPrincipalCodigo,
		emp.CNAEPrincipalDesc,
		emp.CNAEsSecundarios,
		r.Status,
	})
}

func (e *Escritor) GravarErro(cnpj, motivo string) {
	e.csvErros.Write([]string{formatarCNPJ(cnpj), motivo})
}

// Flush salva o buffer em disco. Chamado a cada 500 linhas e no final.
func (e *Escritor) Flush() {
	e.csvResultado.Flush()
	e.csvErros.Flush()
}

func (e *Escritor) Fechar() {
	e.Flush()
	e.arquivoRes.Close()
	e.arquivoErr.Close()
}

// nomeArquivoErros deriva o nome do arquivo de erros.
// ex: resultado.csv → resultado-erros.csv
func nomeArquivoErros(caminho string) string {
	ext := filepath.Ext(caminho)
	base := strings.TrimSuffix(caminho, ext)
	return base + "-erros" + ext
}

// formatarCNPJ formata 14 dígitos como XX.XXX.XXX/XXXX-XX.
func formatarCNPJ(s string) string {
	d := apenasDigitosSaida(s)
	if len(d) != 14 {
		return s
	}
	return fmt.Sprintf("%s.%s.%s/%s-%s", d[0:2], d[2:5], d[5:8], d[8:12], d[12:14])
}

func apenasDigitosSaida(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
