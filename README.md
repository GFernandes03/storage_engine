# 💾 Persistent Storage Engine — Estrutura de Dados II

Mecanismo de armazenamento persistente do tipo **chave-valor (`uint64` → `string` de tamanho variável)**, desenvolvido em Go como projeto da disciplina de Estrutura de Dados II.

O sistema foi projetado para operar diretamente sobre a memória secundária, permitindo armazenar e consultar conjuntos de dados maiores que a memória RAM disponível, sem exigir o carregamento integral das informações em memória.

A solução utiliza uma arquitetura híbrida inspirada em *Log-Structured Storage*, combinando um arquivo de dados sequencial (*Append-Only Log*), um índice ordenado em disco e um buffer limitado em memória RAM.

---

## 👥 Integrantes do Grupo

- **GUILHERME FERNANDES DE AZEVEDO ROCHA** — Matrícula: `20230001015`
- **WANDERSON DE SOUZA SANTIAGO** — Matrícula: `20230018738`

---

## 🛠️ Pré-requisitos e Ambiente de Execução

Para compilar e executar o projeto, são necessários:

- **Sistema Operacional:** Linux ou ambiente POSIX com suporte ao `bash`.
- **Linguagem:** Go 1.22 ou superior.
- **Dependências externas:** nenhuma. O projeto utiliza exclusivamente a biblioteca padrão do Go, incluindo:
  - `encoding/binary`
  - `encoding/json`
  - `hash/crc32`
  - `os`
  - `io`
- **Validação dos resultados (opcional):** Python 3.8 ou superior, necessário para executar o script `check_results.py`.

---

## 🚀 Como Compilar e Executar

O projeto disponibiliza o script `run.sh`, localizado na raiz do repositório.

Esse script verifica a existência do binário `engine_bin`. Caso ele não exista, realiza automaticamente a compilação do mecanismo utilizando `go build` e, em seguida, executa o programa repassando os argumentos informados.

### 1. Conceder permissão de execução

Na primeira execução, conceda permissão ao script:

```bash
chmod +x run.sh
```

### 2. Executar o mecanismo

O contrato padrão de execução utiliza os seguintes argumentos:

```bash
./run.sh --data-dir CAMINHO_DADOS --input CAMINHO_ENTRADA.jsonl --output CAMINHO_SAIDA.jsonl
```

**Parâmetros:**

| Parâmetro | Descrição |
|---|---|
| `--data-dir` | Diretório onde serão armazenados os arquivos persistentes. |
| `--input` | Arquivo JSONL contendo as operações de entrada. |
| `--output` | Arquivo JSONL onde serão registrados os resultados das operações. |

---

## 🧪 Executando os Testes do Grupo

O diretório `tests/` contém os arquivos de entrada e os resultados esperados para validar o funcionamento do mecanismo de armazenamento.

Os testes contemplam casos de fronteira e operações importantes, como:

- Chave com valor `0`.
- Chave com valor máximo de `uint64` (`MaxUint64`).
- Armazenamento de valores vazios (`""`).
- Sobrescrita de valores existentes.
- Remoção idempotente.
- Reinserção de chaves removidas.
- Verificação da integridade dos dados por meio da operação `VERIFY`.
- Persistência das informações após o encerramento e a reinicialização do processo.

### Etapa 1 — Inserções, atualizações e remoções

Execute o primeiro conjunto de operações:

```bash
./run.sh --data-dir ./tmp-test-data --input ./tests/group-setup.jsonl --output ./tmp-setup-out.jsonl
```

Em seguida, compare os resultados obtidos com o arquivo esperado:

```bash
python3 scripts/check_results.py ./tests/group-setup.expected.jsonl ./tmp-setup-out.jsonl
```

### Etapa 2 — Reinicialização e persistência

Execute o segundo conjunto de operações utilizando o mesmo diretório de dados da etapa anterior:

```bash
./run.sh --data-dir ./tmp-test-data --input ./tests/group-restart.jsonl --output ./tmp-restart-out.jsonl
```

Valide os resultados:

```bash
python3 scripts/check_results.py ./tests/group-restart.expected.jsonl ./tmp-restart-out.jsonl
```

Essa segunda etapa permite verificar se os dados permanecem disponíveis após o encerramento e a inicialização de um novo processo.

---

## 🏗️ Arquitetura e Formato dos Arquivos Persistentes

Para permitir o armazenamento de grandes volumes de dados sem depender da memória RAM, o mecanismo utiliza dois arquivos binários dentro do diretório informado em `--data-dir`.

### 1. `data.bin` — Append-Only Log

Arquivo responsável por armazenar sequencialmente todas as operações de escrita realizadas no mecanismo, incluindo operações `PUT` e marcadores de remoção (*tombstones*) gerados por operações `DELETE`.

Cada registro possui tamanho variável e segue o seguinte formato binário, utilizando a representação *Little Endian*:

| Campo | Tamanho | Descrição |
|---|---:|---|
| Magic | 4 bytes | Assinatura fixa `0x53454E47` (`SENG`), utilizada para identificação do registro. |
| Status | 1 byte | Indica se o registro está ativo (`1`) ou removido (`0`). |
| Key | 8 bytes | Chave inteira sem sinal (`uint64`). |
| ValLen | 4 bytes | Comprimento do valor em bytes (`uint32`). |
| Value | N bytes | Conteúdo do valor em UTF-8, com tamanho variável. |
| CRC32 | 4 bytes | Checksum IEEE calculado sobre o cabeçalho e o valor, utilizado na verificação de integridade. |

O formato *Append-Only* permite que novas operações sejam adicionadas ao final do arquivo, preservando os registros anteriores.

### 2. `index.bin` — Índice Ordenado em Disco

Arquivo responsável por armazenar o índice das chaves e suas respectivas posições dentro de `data.bin`.

As entradas possuem tamanho fixo de **17 bytes** e são organizadas em ordem crescente de chave.

| Campo | Tamanho | Descrição |
|---|---:|---|
| Key | 8 bytes | Chave do registro (`uint64`). |
| Offset | 8 bytes | Posição do registro correspondente dentro de `data.bin` (`int64`). |
| Active | 1 byte | Indica se a chave está ativa (`1`) ou removida (`0`). |

A organização ordenada permite realizar buscas binárias diretamente no arquivo, sem precisar carregar todo o índice na memória RAM.

---

## ⚙️ Gerenciamento de Memória e Operações

### Buffer em Memória (`memIndex`)

As operações de escrita mais recentes são inicialmente armazenadas em um buffer em memória RAM, identificado como `memIndex`.

Esse buffer possui um limite de **5.000 chaves (`MaxMemEntries = 5000`)**.

Quando o limite é atingido, ou durante operações de encerramento e verificação (`VERIFY`), o mecanismo realiza a sincronização das informações com o índice persistente.

### Merge em Streaming

Durante o processo de sincronização (*flush*), o buffer é ordenado e combinado sequencialmente com o conteúdo existente em `index.bin`.

O novo índice é gravado em um arquivo temporário chamado `index.tmp`. Após a conclusão da gravação, o arquivo temporário substitui o índice anterior por meio de `os.Rename`.

Essa estratégia permite atualizar o índice sem precisar carregar todo o seu conteúdo simultaneamente na memória RAM.

### Operação de Leitura (`GET`)

As consultas seguem duas etapas:

1. Primeiro, o mecanismo verifica o buffer `memIndex`, onde as buscas possuem complexidade média de **O(1)**.
2. Caso a chave não seja encontrada no buffer, é realizada uma busca binária diretamente em `index.bin`, utilizando operações de leitura em posições específicas do arquivo (`ReadAt`).

Dessa forma, a busca no índice persistente apresenta complexidade de **O(log N)** em número de acessos ao disco, mantendo o consumo adicional de memória constante (**O(1)**).

---

## ⚠️ Limitações Conhecidas

Apesar de atender aos objetivos propostos, a implementação possui algumas limitações:

### 1. Ausência de Compactação (*Garbage Collection*)

Como o arquivo `data.bin` utiliza o modelo *Append-Only*, registros antigos de chaves sobrescritas e registros removidos continuam ocupando espaço em disco.

Não existe, nesta versão, um mecanismo de compactação para eliminar registros que não são mais necessários.

### 2. Custo de Atualização do Índice

A cada operação de *flush*, o arquivo `index.bin` é reescrito sequencialmente por meio do processo de *merge*.

Essa abordagem apresenta custo de **O(N)** em operações de escrita no disco, priorizando a simplicidade da implementação e o baixo consumo de memória em vez de otimizar cargas intensivas de escrita aleatória.

### 3. Ausência de Recuperação Completa após Falhas Abruptas (*Crash Recovery*)

Nesta versão, não existe um mecanismo dedicado de *Write-Ahead Logging* (WAL) para reconstruir automaticamente o índice a partir de `data.bin` após uma falha abrupta durante uma operação de escrita.

Portanto, não há garantia de recuperação automática da consistência do índice em todas as situações de interrupção inesperada.

---

## 📦 Checklist Final para Entrega

Antes de gerar o arquivo `.zip`, certifique-se de que os testes do grupo foram executados e validados e que o documento `report.pdf` foi gerado conforme as orientações do trabalho, com extensão de 2 a 4 páginas.

A raiz da pasta `storage-engine` deve conter os seguintes itens:

```text
storage-engine/
├── cmd/
├── internal/
├── tests/
│   ├── group-setup.jsonl
│   ├── group-setup.expected.jsonl
│   ├── group-restart.jsonl
│   └── group-restart.expected.jsonl
├── go.mod
├── README.md
├── run.sh
└── report.pdf
```

Antes de compactar, remova arquivos temporários, binários e resultados gerados durante os testes, como:

- `engine_bin.exe`
- `check_results.py`
- `persistence-*.jsonl`
- `*-results.jsonl`
- `out*.jsonl`
- `dados_teste`
- `data-publica`

O arquivo final deve seguir o padrão de nomenclatura solicitado para a entrega:

```text
ED2_2026_2_grupo-XX.zip
```

Substitua `XX` pelo número correspondente ao grupo.

---

## 📚 Objetivo Acadêmico

O projeto foi desenvolvido como atividade prática da disciplina de **Estrutura de Dados II**, com o objetivo de aplicar conceitos de armazenamento persistente, organização de dados em disco, indexação, busca binária, manipulação de arquivos binários e gerenciamento eficiente de memória.

A implementação busca demonstrar como estruturar um mecanismo de armazenamento chave-valor capaz de trabalhar com conjuntos de dados maiores que a memória RAM disponível, utilizando técnicas de acesso direto ao disco e sincronização de índices.