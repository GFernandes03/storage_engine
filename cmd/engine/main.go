package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"storage-engine/internal/storage"
)

// ID é json.RawMessage para devolver exatamente o mesmo id recebido.
type Request struct {
	ID    json.RawMessage `json:"id"`
	Op    string          `json:"op"`
	Key   *uint64         `json:"key"`
	Value string          `json:"value"`
}

type Response struct {
	ID      json.RawMessage `json:"id"`
	Status  string          `json:"status"`
	Value   *string         `json:"value,omitempty"`
	Message string          `json:"message,omitempty"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

// run contém toda a lógica. Como os defers rodam antes de main chamar
// os.Exit, o engine sempre é fechado (índice persistido) e a saída é gravada.
func run() (err error) {
	dataDir := flag.String("data-dir", "", "Diretório de armazenamento persistente")
	inputPath := flag.String("input", "", "Arquivo JSONL de entrada")
	outputPath := flag.String("output", "", "Arquivo JSONL de saída")
	flag.Parse()

	if *dataDir == "" || *inputPath == "" || *outputPath == "" {
		return fmt.Errorf("uso: run.sh --data-dir CAMINHO --input CAMINHO --output CAMINHO")
	}

	eng, err := storage.Open(*dataDir)
	if err != nil {
		return fmt.Errorf("erro ao inicializar engine: %w", err)
	}
	defer func() {
		if cerr := eng.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("erro ao fechar engine: %w", cerr)
		}
	}()

	inFile, err := os.Open(*inputPath)
	if err != nil {
		return fmt.Errorf("erro ao abrir input: %w", err)
	}
	defer inFile.Close()

	outFile, err := os.Create(*outputPath)
	if err != nil {
		return fmt.Errorf("erro ao criar output: %w", err)
	}
	defer outFile.Close()

	writer := bufio.NewWriter(outFile)
	defer func() {
		if ferr := writer.Flush(); ferr != nil && err == nil {
			err = fmt.Errorf("erro ao gravar output: %w", ferr)
		}
	}()

	// bufio.Reader (em vez de Scanner) não tem limite de tamanho de linha.
	reader := bufio.NewReader(inFile)
	for {
		line, rerr := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			writeResponse(writer, handle(eng, line))
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fmt.Errorf("erro na leitura do input: %w", rerr)
		}
	}
	return nil
}

// handle processa uma linha e sempre devolve uma resposta com o id da entrada.
func handle(eng *storage.Engine, line []byte) Response {
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		// Tenta ao menos recuperar o id para a resposta de erro.
		var idOnly struct {
			ID json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(line, &idOnly)
		return Response{ID: idOnly.ID, Status: "error", Message: "JSON inválido: " + err.Error()}
	}

	resp := Response{ID: req.ID}
	op := strings.ToLower(req.Op)

	if (op == "put" || op == "get" || op == "delete") && req.Key == nil {
		resp.Status = "error"
		resp.Message = "campo key ausente"
		return resp
	}

	switch op {
	case "put":
		if err := eng.Put(*req.Key, req.Value); err != nil {
			resp.Status, resp.Message = "error", err.Error()
		} else {
			resp.Status = "ok"
		}

	case "get":
		val, found, err := eng.Get(*req.Key)
		if err != nil {
			resp.Status, resp.Message = "error", err.Error()
		} else if !found {
			resp.Status = "not_found"
		} else {
			resp.Status = "ok"
			resp.Value = &val
		}

	case "delete":
		if err := eng.Delete(*req.Key); err != nil {
			resp.Status, resp.Message = "error", err.Error()
		} else {
			resp.Status = "ok"
		}

	case "verify":
		if err := eng.Verify(); err != nil {
			resp.Status, resp.Message = "error", err.Error()
		} else {
			resp.Status = "ok"
		}

	default:
		resp.Status = "error"
		resp.Message = "operação desconhecida: " + req.Op
	}
	return resp
}

func writeResponse(w *bufio.Writer, resp Response) {
	b, _ := json.Marshal(resp)
	w.Write(b)
	w.WriteByte('\n')
}
