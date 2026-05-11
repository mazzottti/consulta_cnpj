package cmd

import "strings"

var categorias = map[string][]string{
	"isp": {"6190601", "6110802", "6110803", "6120599"},
}

func CategoriasDisponiveis() []string {
	nomes := make([]string, 0, len(categorias))
	for k := range categorias {
		nomes = append(nomes, k)
	}
	return nomes
}

func CodigosDaCategoria(nome string) ([]string, bool) {
	codigos, ok := categorias[strings.ToLower(nome)]
	return codigos, ok
}

// TemCNAE verifica se a empresa possui algum dos códigos na lista,
// checando CNAE principal e todos os secundários.
func TemCNAE(empresa *Empresa, codigos []string) bool {
	for _, codigo := range codigos {
		if apenasDigitos(empresa.CNAEPrincipalCodigo) == codigo {
			return true
		}
	}
	for _, bloco := range strings.Split(empresa.CNAEsSecundarios, ";\n") {
		partes := strings.SplitN(strings.TrimSpace(bloco), "|", 2)
		if len(partes) == 0 {
			continue
		}
		if apenasDigitos(partes[0]) != "" {
			for _, codigo := range codigos {
				if apenasDigitos(partes[0]) == codigo {
					return true
				}
			}
		}
	}
	return false
}
