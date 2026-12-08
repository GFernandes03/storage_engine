# Persistent Storage Engine — Estrutura de Dados II (2026/2)

Mecanismo de armazenamento persistente do tipo **chave-valor** (`uint64` → valor de tamanho variável), desenvolvido em **Go** para o Trabalho Semestral *Adaptive Storage Engine Challenge*.

O engine guarda, recupera e remove dados em arquivos binários criados e controlados pelo próprio grupo, e continua funcional depois de ser encerrado e iniciado novamente. Ele não mantém o dataset inteiro em RAM: apenas um pequeno buffer de índice fica em memória, e todo o resto é lido do disco sob demanda.

---

## Integrantes do grupo

- **Guilherme Fernandes de Azevedo Rocha** — Matrícula: `20230001015`
- **Wanderson de Souza Santiago** — Matrícula: `20230018738`

---

## Linguagem e pré-requisitos

| Item | Requisito |
|---|---|
| Linguagem | **Go 1.22 ou superior** (desenvolvido e testado com Go 1.22+) |
| Sistema operacional | **Windows 10** (ambiente de referência) com `powershell` |
| Dependências externas | Nenhuma. Apenas a biblioteca padrão do Go (`encoding/binary`, `encoding/json`, `hash/crc32`, `bufio`, `os`, `io`, `sort`) |
| Validação dos resultados | Python 3.8+ (somente para executar `scripts/check_results.py`) |

Executamos os comandos pelo **Git Bash** ou pelo **WSL**, pois o `run.sh` é um script bash.

---

## Estrutura do repositório

```text
.
├── README.md                 # este arquivo
├── run.sh                    # compila (go build) e executa o engine
├── go.mod
├── cmd/engine/main.go        # leitura do JSONL, despacho das operações e escrita das respostas
├── internal/storage/
│   ├── engine.go             # engine: Put, Get, Delete, Verify, Flush, Close
│   └── record.go             # formato binário dos registros de dados e do índice
├── tests/                    # testes criados pelo grupo (entrada + saída esperada)
├── workloads/public/         # workload público fornecido pela disciplina
├── scripts/check_results.py  # verificador (compara saída obtida x esperada)
└── report.pdf                # relatório do trabalho
```

---

## Como compilar e executar

O `run.sh` compila o projeto automaticamente com `go build` (gerando o binário `engine_bin` na raiz) e, em seguida, executa o engine repassando os argumentos. Não é necessário compilar manualmente.

```bash
chmod +x run.sh      # apenas na primeira vez
./run.sh --data-dir CAMINHO_DADOS --input CAMINHO_ENTRADA.jsonl --output CAMINHO_SAIDA.jsonl
```

| Parâmetro | Descrição |
|---|---|
| `--data-dir` | Diretório dos arquivos persistentes. É criado se não existir e **sobrevive entre execuções** quando o mesmo valor é usado. |
| `--input` | Arquivo JSONL com as operações, processadas em ordem. |
| `--output` | Arquivo JSONL com exatamente uma resposta por operação de entrada. |

Para compilar manualmente, sem o `run.sh`: `go build -o engine_bin ./cmd/engine`.

### Protocolo (JSON Lines, UTF-8)

Cada linha de entrada é um objeto JSON com `id` único. A resposta repete o mesmo `id`.

| Operação | Entrada | Resposta |
|---|---|---|
| PUT | `{"id":1,"op":"put","key":91,"value":"abc"}` | `{"id":1,"status":"ok"}` |
| GET (existe) | `{"id":2,"op":"get","key":91}` | `{"id":2,"status":"ok","value":"abc"}` |
| GET (não existe) | `{"id":4,"op":"get","key":7}` | `{"id":4,"status":"not_found"}` |
| DELETE | `{"id":3,"op":"delete","key":91}` | `{"id":3,"status":"ok"}` |
| VERIFY | `{"id":5,"op":"verify"}` | `{"id":5,"status":"ok"}` |

Comportamentos relevantes:

- `PUT` sobre uma chave existente **substitui** o valor; uma chave removida pode ser **reinserida**.
- `DELETE` é idempotente: remover uma chave inexistente também responde `ok`.
- Falhas geram resposta explícita, sem encerrar o programa e mantendo o `id` da entrada:
  `{"id":..., "status":"error", "message":"..."}`. Isso vale para JSON inválido, operação desconhecida, campo `key` ausente e erros de E/S ou de integridade (como no `VERIFY`).
- Linhas em branco são ignoradas. Não há limite de tamanho por linha de entrada.
- Chaves aceitam todo o intervalo `uint64` (`0` até `18446744073709551615`) e valores podem ser vazios.

---

## Validação pública

Os dois testes públicos devem ser executados **em sequência, usando o mesmo diretório de dados**. A segunda execução é um novo processo e verifica a persistência.

```bash
rm -rf ./data-publica

./run.sh --data-dir ./data-publica --input workloads/public/persistence-setup.jsonl --output setup-results.jsonl
python3 scripts/check_results.py workloads/public/persistence-setup.expected.jsonl setup-results.jsonl

./run.sh --data-dir ./data-publica --input workloads/public/persistence-restart.jsonl --output restart-results.jsonl
python3 scripts/check_results.py workloads/public/persistence-restart.expected.jsonl restart-results.jsonl
```

Resultado esperado: `PASS` nos dois comandos de verificação.

---

## Testes do grupo

O diretório `tests/` contém dois pares de arquivos (entrada e saída esperada), também executados em sequência sobre o mesmo diretório de dados:

```bash
rm -rf ./tmp-test-data

./run.sh --data-dir ./tmp-test-data --input tests/group-setup.jsonl --output tmp-setup-out.jsonl
python3 scripts/check_results.py tests/group-setup.expected.jsonl tmp-setup-out.jsonl

./run.sh --data-dir ./tmp-test-data --input tests/group-restart.jsonl --output tmp-restart-out.jsonl
python3 scripts/check_results.py tests/group-restart.expected.jsonl tmp-restart-out.jsonl
```

Esses testes cobrem: chave `0`; chave máxima `uint64`; valor vazio; sobrescrita; remoção de chave existente e de chave inexistente; reinserção de chave removida; `VERIFY`; e persistência após reinicialização do processo.

Além deles, o engine foi validado com cargas maiores que o buffer de índice (acima de 5.000 chaves, forçando vários *flushes*), com sobrescritas e remoções intercaladas, valores de tamanhos variados (de vazio até dezenas de KB, com acentos e caracteres especiais) e vários reinícios, comparando cada resposta com um modelo em memória. Também foram testadas corrupções propositais de `data.bin` e `index.bin`, que o `VERIFY` detecta.

---

## Arquitetura

A solução é inspirada em *log-structured storage* e combina três componentes:

1. **`data.bin` — log de dados append-only.** Todo `PUT` e todo `DELETE` é acrescentado ao final do arquivo. Nada é sobrescrito no lugar.
2. **`index.bin` — índice ordenado em disco.** Entradas de tamanho fixo (17 bytes), ordenadas por chave, que apontam para o registro mais recente de cada chave em `data.bin`.
3. **`memIndex` — buffer de índice em RAM.** Guarda as últimas alterações (no máximo `MaxMemEntries = 5000` chaves). Os **valores nunca ficam em RAM**; só as entradas de índice recentes.

### Fluxo das operações

- **PUT:** acrescenta um registro ativo ao fim de `data.bin` e registra a chave em `memIndex`. Quando `memIndex` atinge 5.000 chaves, é feito um *flush*.
- **DELETE:** acrescenta um registro marcador de remoção (*tombstone*) ao fim de `data.bin` e registra a chave como inativa em `memIndex`.
- **GET:** consulta primeiro `memIndex` (alterações recentes). Se a chave não está lá, faz **busca binária direta em `index.bin`** (`ReadAt`, sem carregar o índice em memória), com custo O(log N) leituras. Se a entrada está ativa, lê o valor em `data.bin` pelo offset.
- **Flush:** ordena `memIndex` e faz um *merge* em *streaming* com `index.bin`, gravando o novo índice em `index.tmp`. Depois o `index.tmp` substitui o `index.bin` por `os.Rename`. Em conflito de chave, a versão mais recente (de `memIndex`) vence. O merge usa memória constante além do buffer.
- **VERIFY:** executa um *flush* e então confere a integridade dos dois arquivos (detalhes abaixo).
- **Fechamento:** ao final da execução (`Close`), o buffer é descarregado no índice e os dois arquivos recebem `fsync`.

### Por que esta solução

O enunciado não exige uma estrutura específica e permite começar por uma solução simples e justificada. O log append-only torna escritas sequenciais e simples (sem mover dados existentes). O índice ordenado em arquivo permite busca binária sem carregar o dataset em RAM, atendendo ao requisito de suportar dados maiores que a memória. O custo é a reescrita sequencial do índice a cada *flush*, assumido conscientemente em troca de simplicidade e de menor risco de bugs (ver limitações).

---

## Formato dos arquivos persistentes

Todos os inteiros usam **Little Endian**. Os dois arquivos ficam dentro de `--data-dir`.

### `data.bin` — registros de tamanho variável

| Campo | Tamanho | Descrição |
|---|---:|---|
| Magic | 4 bytes | Assinatura fixa `0x53454E47` (`"SENG"`) |
| Status | 1 byte | `1` = registro ativo (PUT); `0` = remoção (tombstone) |
| Key | 8 bytes | Chave `uint64` |
| ValLen | 4 bytes | Tamanho do valor em bytes (`uint32`) |
| Value | `ValLen` bytes | Valor em UTF-8 (vazio em tombstones) |
| CRC32 | 4 bytes | CRC32 (IEEE) calculado sobre Magic, Status, Key, ValLen e Value |

### `index.bin` — entradas de tamanho fixo, ordenadas por chave

| Campo | Tamanho | Descrição |
|---|---:|---|
| Key | 8 bytes | Chave `uint64` (estritamente crescente no arquivo) |
| Offset | 8 bytes | Posição do registro mais recente da chave em `data.bin` (`int64`) |
| Active | 1 byte | `1` = chave ativa; `0` = chave removida |

O arquivo temporário `index.tmp` existe apenas durante um *flush*.

---

## Persistência e integridade

- Dados inseridos ou atualizados permanecem disponíveis após o encerramento normal e a reinicialização, pois `data.bin` é gravado a cada operação e o índice é persistido no `Close` (com `fsync`) e nos *flushes*.
- A troca do índice é feita por `index.tmp` + `os.Rename`, evitando deixar um `index.bin` gravado pela metade em caso de falha durante a escrita do arquivo temporário.
- O **`VERIFY`** valida:
  1. cada registro de `data.bin`: *magic*, tamanho (sem truncamento) e **CRC32**;
  2. o tamanho de `index.bin` (múltiplo de 17 bytes) e se ele não está vazio quando `data.bin` tem registros;
  3. a **ordenação estrita** das chaves do índice (sem duplicatas);
  4. a **consistência de cada entrada do índice com `data.bin`**: offset dentro do arquivo, *magic* válido, mesma chave e mesmo estado (ativo/removido) do registro apontado.
- Erros de E/S ou de integridade são devolvidos como resposta `status: "error"` com mensagem clara, sem encerramento silencioso. Se ocorrer um erro fatal (por exemplo, falha ao ler o input), o engine ainda fecha os arquivos e grava as respostas já produzidas antes de sair com código diferente de zero.

---

## Limitações conhecidas

1. **Sem compactação (garbage collection).** `data.bin` só cresce: valores sobrescritos e removidos continuam ocupando espaço.
2. **Custo do flush.** A cada *flush* o `index.bin` é reescrito por inteiro, com custo O(N) de escrita sequencial no disco. É adequado aos datasets pequenos do trabalho, mas não escalaria bem para cargas de escrita muito intensas sobre índices enormes.
3. **Sem recuperação após falha abrupta (crash recovery).** Conforme o enunciado, não é requisito. Se o processo for morto no meio de uma execução, as últimas entradas ainda não descarregadas no índice podem não aparecer nele, e o engine não reconstrói o índice a partir de `data.bin`. O `VERIFY` detecta o caso de índice vazio, mas não reconstrói.
4. **Cobertura do `VERIFY`.** Ele confere o índice contra o log, mas não detecta uma chave presente em `data.bin` que simplesmente não consta em um índice não vazio (isso exigiria uma busca no índice por registro).
5. **Leitura sem conferir CRC.** O `GET` lê o valor pelo offset sem recalcular o CRC; a verificação de checksum é feita pelo `VERIFY`.
6. **Valores como texto.** O protocolo JSON usa strings UTF-8; valores binários arbitrários não são suportados.
7. **Processo único.** Não há controle de concorrência entre processos usando o mesmo `--data-dir` ao mesmo tempo.

---

## Relatório e uso de ferramentas de IA

O arquivo `report.pdf` contém arquitetura, formato dos arquivos, persistência, limitações, resultados de dois workloads, a contribuição de cada integrante e a nota sobre o uso de ferramentas de IA generativa.
