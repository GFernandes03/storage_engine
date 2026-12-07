package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"storage-engine/internal/storage"
)

type Request struct {
	ID    int64  `json:"id"`
	Op    string `json:"op"`
	Key   uint64 `json:"key"`
	Value string `json:"value"`
}

type Response struct {
	ID      int64   `json:"id"`
	Status  string  `json:"status"`
	Value   *string `json:"value,omitempty"`
	Message string  `json:"message,omitempty"`
}

func main() {
	dataDir := flag.String("data-dir", "", "Diretório de armazenamento persistente")
	inputPath := flag.String("input", "", "Arquivo JSONL de entrada")
	outputPath := flag.String("output", "", "Arquivo JSONL de saída")
	flag.Parse()

	if *dataDir == "" || *inputPath == "" || *outputPath == "" {
		fmt.Fprintln(os.Stderr, "Uso: run.sh --data-dir CAMINHO --input CAMINHO --output CAMINHO")
		os.Exit(1)
	}

	eng, err := storage.Open(*dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao inicializar engine: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if err := eng.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "Erro ao fechar engine: %v\n", err)
		}
	}()

	inFile, err := os.Open(*inputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao abrir input: %v\n", err)
		os.Exit(1)
	}
	defer inFile.Close()

	outFile, err := os.Create(*outputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao criar output: %v\n", err)
		os.Exit(1)
	}
	defer outFile.Close()

	// Aumenta o buffer do scanner para suportar valores grandes (ex: até 16 MB por linha)
	scanner := bufio.NewScanner(inFile)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	writer := bufio.NewWriter(outFile)
	defer writer.Flush()

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var req Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			resp := Response{ID: 0, Status: "error", Message: "JSON inválido: " + err.Error()}
			writeResponse(writer, resp)
			continue
		}

		var resp Response
		resp.ID = req.ID

		switch strings.ToLower(req.Op) {
		case "put":
			if err := eng.Put(req.Key, req.Value); err != nil {
				resp.Status = "error"
				resp.Message = err.Error()
			} else {
				resp.Status = "ok"
			}

		case "get":
			val, found, err := eng.Get(req.Key)
			if err != nil {
				resp.Status = "error"
				resp.Message = err.Error()
			} else if !found {
				resp.Status = "not_found"
			} else {
				resp.Status = "ok"
				resp.Value = &val
			}

		case "delete":
			if err := eng.Delete(req.Key); err != nil {
				resp.Status = "error"
				resp.Message = err.Error()
			} else {
				resp.Status = "ok"
			}

		case "verify":
			if err := eng.Verify(); err != nil {
				resp.Status = "error"
				resp.Message = err.Error()
			} else {
				resp.Status = "ok"
			}

		default:
			resp.Status = "error"
			resp.Message = "operação desconhecida: " + req.Op
		}

		writeResponse(writer, resp)
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "Erro na leitura do input: %v\n", err)
		os.Exit(1)
	}
}

func writeResponse(w *bufio.Writer, resp Response) {
	b, _ := json.Marshal(resp)
	w.Write(b)
	w.WriteByte('\n')
}
