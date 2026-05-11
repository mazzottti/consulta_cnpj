package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"time"
)

// -----------------------------------------------------------------------
// Cache CNAE do IBGE
// Baixado uma vez no início, usado para resolver descrições do OpenCNPJ.
// -----------------------------------------------------------------------

type CacheCNAE map[string]string // codigo → descricao

func CarregarCacheCNAE(ctx context.Context) (CacheCNAE, error) {
	url := "https://servicodados.ibge.gov.br/api/v2/cnae/subclasses"

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("não foi possível baixar a tabela CNAE: %w", err)
	}
	defer resp.Body.Close()

	var lista []struct {
		ID        string `json:"id"`
		Descricao string `json:"descricao"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&lista); err != nil {
		return nil, fmt.Errorf("erro ao ler tabela CNAE: %w", err)
	}

	cache := make(CacheCNAE, len(lista))
	for _, item := range lista {
		cache[apenasDigitos(item.ID)] = strings.TrimSpace(item.Descricao)
	}
	return cache, nil
}

func (c CacheCNAE) descricao(codigo string) string {
	return c[apenasDigitos(codigo)]
}

// -----------------------------------------------------------------------
// Consulta principal — BrasilAPI com fallback para OpenCNPJ
// -----------------------------------------------------------------------

func ConsultarCNPJ(ctx context.Context, cnpj string, tentativas int, cache CacheCNAE) Resultado {
	inicio := time.Now()

	cnpj = apenasDigitos(cnpj)
	if len(cnpj) != 14 {
		return Resultado{CNPJ: cnpj, Status: "ERRO", Erro: "CNPJ inválido", Duracao: time.Since(inicio)}
	}

	// Tenta BrasilAPI primeiro.
	empresa, err := tentarBrasilAPI(ctx, cnpj, tentativas)
	if err == nil {
		return Resultado{CNPJ: cnpj, Empresa: empresa, Status: "OK", Duracao: time.Since(inicio)}
	}

	// 404 é definitivo — não adianta tentar o fallback.
	if errors.Is(err, errNaoEncontrado) {
		return Resultado{CNPJ: cnpj, Status: "NAO_ENCONTRADO", Duracao: time.Since(inicio)}
	}

	// Contexto cancelado (Ctrl-C).
	if ctx.Err() != nil {
		return Resultado{CNPJ: cnpj, Status: "ERRO", Erro: "cancelado", Duracao: time.Since(inicio)}
	}

	// Fallback: tenta OpenCNPJ.
	empresa, err = tentarOpenCNPJ(ctx, cnpj, tentativas, cache)
	if err == nil {
		return Resultado{CNPJ: cnpj, Empresa: empresa, Status: "OK", Duracao: time.Since(inicio)}
	}
	if errors.Is(err, errNaoEncontrado) {
		return Resultado{CNPJ: cnpj, Status: "NAO_ENCONTRADO", Duracao: time.Since(inicio)}
	}

	return Resultado{
		CNPJ:    cnpj,
		Status:  "ERRO",
		Erro:    err.Error(),
		Duracao: time.Since(inicio),
	}
}

// -----------------------------------------------------------------------
// BrasilAPI
// Documentação: https://brasilapi.com.br/docs#tag/CNPJ
// Já retorna código e descrição do CNAE — não precisa do cache.
// -----------------------------------------------------------------------

var errNaoEncontrado = errors.New("não encontrado")
var errRateLimit = errors.New("rate limit")

func tentarBrasilAPI(ctx context.Context, cnpj string, tentativas int) (*Empresa, error) {
	url := "https://brasilapi.com.br/api/cnpj/v1/" + cnpj

	var ultimoErro error
	for i := 1; i <= tentativas; i++ {
		empresa, err := chamarAPI(ctx, url, parseBrasilAPI)
		if err == nil {
			return empresa, nil
		}
		ultimoErro = err

		// Erros definitivos — não tenta de novo.
		if errors.Is(err, errNaoEncontrado) || ctx.Err() != nil {
			return nil, err
		}

		aguardar(ctx, i, errors.Is(err, errRateLimit))
	}
	return nil, ultimoErro
}

func parseBrasilAPI(body []byte) (*Empresa, error) {
	var dados struct {
		CNPJ                       string `json:"cnpj"`
		RazaoSocial                string `json:"razao_social"`
		NomeFantasia               string `json:"nome_fantasia"`
		DescricaoSituacaoCadastral string `json:"descricao_situacao_cadastral"`
		CEP                        string `json:"cep"`
		UF                         string `json:"uf"`
		Municipio                  string `json:"municipio"`
		Bairro                     string `json:"bairro"`
		Logradouro                 string `json:"logradouro"`
		Numero                     string `json:"numero"`
		Complemento                string `json:"complemento"`
		CNAEFiscal                 int    `json:"cnae_fiscal"`
		CNAEFiscalDescricao        string `json:"cnae_fiscal_descricao"`
		CNAEsSecundarios           []struct {
			Codigo    int    `json:"codigo"`
			Descricao string `json:"descricao"`
		} `json:"cnaes_secundarios"`
	}

	if err := json.Unmarshal(body, &dados); err != nil {
		return nil, err
	}

	var secundarios []string
	for _, c := range dados.CNAEsSecundarios {
		secundarios = append(secundarios, fmt.Sprintf("%d|%s", c.Codigo, c.Descricao))
	}

	return &Empresa{
		CNPJ:                dados.CNPJ,
		RazaoSocial:         dados.RazaoSocial,
		NomeFantasia:        dados.NomeFantasia,
		Situacao:            dados.DescricaoSituacaoCadastral,
		CEP:                 dados.CEP,
		UF:                  dados.UF,
		Municipio:           dados.Municipio,
		Bairro:              dados.Bairro,
		Logradouro:          dados.Logradouro,
		Numero:              dados.Numero,
		Complemento:         dados.Complemento,
		CNAEPrincipalCodigo: fmt.Sprintf("%d", dados.CNAEFiscal),
		CNAEPrincipalDesc:   dados.CNAEFiscalDescricao,
		CNAEsSecundarios:    strings.Join(secundarios, ";\n"),
	}, nil
}

// -----------------------------------------------------------------------
// OpenCNPJ — fallback
// Documentação: https://opencnpj.org/
// Retorna apenas código de CNAE — descrição vem do cache do IBGE.
// -----------------------------------------------------------------------

func tentarOpenCNPJ(ctx context.Context, cnpj string, tentativas int, cache CacheCNAE) (*Empresa, error) {
	url := "https://api.opencnpj.org/" + cnpj

	var ultimoErro error
	for i := 1; i <= tentativas; i++ {
		empresa, err := chamarAPI(ctx, url, func(body []byte) (*Empresa, error) {
			return parseOpenCNPJ(body, cache)
		})
		if err == nil {
			return empresa, nil
		}
		ultimoErro = err

		if errors.Is(err, errNaoEncontrado) || ctx.Err() != nil {
			return nil, err
		}

		aguardar(ctx, i, errors.Is(err, errRateLimit))
	}
	return nil, ultimoErro
}

func parseOpenCNPJ(body []byte, cache CacheCNAE) (*Empresa, error) {
	var wrapper struct {
		Data struct {
			CNPJ              string `json:"cnpj"`
			RazaoSocial       string `json:"razaoSocial"`
			NomeFantasia      string `json:"nomeFantasia"`
			SituacaoCadastral string `json:"situacaoCadastral"`
			CEP               string `json:"cep"`
			UF                string `json:"uf"`
			Municipio         string `json:"municipio"`
			Bairro            string `json:"bairro"`
			Logradouro        string `json:"logradouro"`
			Numero            string `json:"numero"`
			Complemento       string `json:"complemento"`
			CNAEFiscal        string `json:"cnaeFiscal"`
			CNAEsSecundarios  []struct {
				Codigo string `json:"codigo"`
			} `json:"cnaesSecundarios"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &wrapper); err != nil {
		return nil, err
	}

	d := wrapper.Data

	// Resolve descrições via cache do IBGE.
	var secundarios []string
	for _, c := range d.CNAEsSecundarios {
		desc := cache.descricao(c.Codigo)
		secundarios = append(secundarios, fmt.Sprintf("%s|%s", c.Codigo, desc))
	}

	return &Empresa{
		CNPJ:                d.CNPJ,
		RazaoSocial:         d.RazaoSocial,
		NomeFantasia:        d.NomeFantasia,
		Situacao:            d.SituacaoCadastral,
		CEP:                 d.CEP,
		UF:                  d.UF,
		Municipio:           d.Municipio,
		Bairro:              d.Bairro,
		Logradouro:          d.Logradouro,
		Numero:              d.Numero,
		Complemento:         d.Complemento,
		CNAEPrincipalCodigo: d.CNAEFiscal,
		CNAEPrincipalDesc:   cache.descricao(d.CNAEFiscal),
		CNAEsSecundarios:    strings.Join(secundarios, ";\n"),
	}, nil
}

// -----------------------------------------------------------------------
// HTTP genérico — evita repetir código de request nos dois clientes
// -----------------------------------------------------------------------

type parserFunc func(body []byte) (*Empresa, error)

func chamarAPI(ctx context.Context, url string, parser parserFunc) (*Empresa, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "consulta_cnpj/1.0")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, errNaoEncontrado
	case http.StatusTooManyRequests:
		return nil, errRateLimit
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status inesperado: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	return parser(body)
}

// -----------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------

// aguardar pausa entre tentativas com backoff exponencial + jitter.
// Rate limit recebe pausa maior.
func aguardar(ctx context.Context, tentativa int, rateLimited bool) {
	base := 500 * time.Millisecond
	if rateLimited {
		base = 2 * time.Second
	}
	pausa := base*time.Duration(1<<tentativa) + time.Duration(rand.Intn(500))*time.Millisecond
	select {
	case <-ctx.Done():
	case <-time.After(pausa):
	}
}

func apenasDigitos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
