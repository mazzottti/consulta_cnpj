# consulta_cnpj

Consulta CNPJs em lote e gera um CSV com os dados da Receita Federal.
Usa a BrasilAPI como fonte principal e o OpenCNPJ como fallback automático.

## Build

```bash
# Linux / Mac
go build -o dist/consulta_cnpj .

# Windows
go build -o dist/consulta_cnpj.exe .
```

## Uso

```bash
consulta_cnpj -i cadastros.csv -o resultado.csv
consulta_cnpj -i cadastros.csv -o resultado.csv -r 2 -w 5
consulta_cnpj -i cadastros.csv -o resultado.csv -c isp
consulta_cnpj -h
```

O CSV de entrada precisa ter uma coluna chamada `cnpj`. Pode estar em qualquer
posição e aceita qualquer formato (com ou sem pontuação).

```
id,nome,cnpj
1,Empresa A,00.394.460/0001-41
2,Empresa B,33000167000101
```

## Flags

| Flag | Padrão | O que faz |
|---|---|---|
| `-i` | — | CSV de entrada (obrigatório) |
| `-o` | — | CSV de saída (obrigatório) |
| `-s` | `,` | Separador do CSV |
| `-w` | `3` | Consultas em paralelo |
| `-r` | `1.0` | Requisições por segundo |
| `-t` | `4` | Tentativas antes de desistir |
| `-c` | — | Filtra por categoria de CNAE (ex: `isp`) |
| `-q` | — | Modo silencioso |
| `-h` | — | Ajuda |

## Filtros de categoria

| Categoria | CNAEs |
|---|---|
| `isp` | 6190601, 6110802, 6110803, 6120599 |

Com `-c isp` o script consulta tudo normalmente, mas salva no CSV apenas as
empresas que tiverem algum desses CNAEs — seja no principal ou nos secundários.

## Arquivos gerados

- `<saida>.csv` — todos os registros que passaram no filtro
- `<saida>-erros.csv` — só os que falharam, com o motivo

## Tempo estimado para 20.000 CNPJs

| `-r` | Tempo |
|---|---|
| `1` | ~5h33min |
| `2` | ~2h47min |
| `3` | ~1h52min |

Comece com o padrão (`-r 1`). Se não aparecerem erros nos primeiros minutos, sobe.

## Fontes

- **BrasilAPI** — fonte principal, já retorna CNAE com descrição
- **OpenCNPJ** — fallback automático quando a BrasilAPI falha
- **IBGE** — tabela de subclasses CNAE, carregada uma vez no início para resolver as descrições que o OpenCNPJ não retorna
