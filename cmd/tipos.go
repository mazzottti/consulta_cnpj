package cmd

import "time"

// Configuracao vem das flags da linha de comando.
type Configuracao struct {
	Entrada    string
	Saida      string
	Workers    int
	RPS        float64
	Tentativas int
	Separador  rune
	Silencioso bool
	Categoria  string
}

// Empresa é o resultado de uma consulta bem-sucedida.
type Empresa struct {
	CNPJ                string
	RazaoSocial         string
	NomeFantasia        string
	Situacao            string
	CEP                 string
	UF                  string
	Municipio           string
	Bairro              string
	Logradouro          string
	Numero              string
	Complemento         string
	CNAEPrincipalCodigo string
	CNAEPrincipalDesc   string
	CNAEsSecundarios    string // formato: "codigo|desc;codigo|desc"
}

// Resultado encapsula o retorno de uma consulta (sucesso ou falha).
type Resultado struct {
	CNPJ    string
	Empresa *Empresa
	Status  string // OK, NAO_ENCONTRADO, ERRO
	Erro    string
	Duracao time.Duration
}

// Tarefa é o trabalho enviado para cada worker.
type Tarefa struct {
	CNPJ string
}
