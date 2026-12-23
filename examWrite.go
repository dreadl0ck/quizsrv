package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	examTimeout   = 5 * time.Minute
	examQueueWait = 30 * time.Second
	examRetention = 24 * time.Hour
)

// examSlot admits one exam at a time, because each one starts PDF converters.
var examSlot = make(chan struct{}, 1)

// limitExams runs one exam generator at a time and stops it when the visitor leaves.
func limitExams(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case examSlot <- struct{}{}:
			defer func() { <-examSlot }()
		case <-r.Context().Done():
			return
		case <-time.After(examQueueWait):
			http.Error(w, "another exam is being created, please try again in a minute", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), examTimeout)
		defer cancel()
		next(w, r.WithContext(ctx))
	}
}

// writeExam stores questions and solutions as Markdown and PDF and returns links to the PDFs.
func writeExam(ctx context.Context, id, examName, questions, solutions string) (links string, err error) {
	files, converter := filepath.Join(*configFolder, "files"), "mdtopdf"
	if *tls {
		// TODO: dont hardcode paths
		files, converter = "/etc/quizsrv/files", "/usr/bin/mdtopdf"
	}
	removeOldExams(files)

	base := filepath.Join(files, id)
	if err := os.MkdirAll(base, 0777); err != nil {
		return "", err
	}
	for _, part := range []struct{ name, text string }{{"Questions", questions}, {"Solutions", solutions}} {
		source := filepath.Join(base, "exam"+part.name+".md")
		if err := os.WriteFile(source, []byte(part.text), 0666); err != nil {
			return "", err
		}
		pdf := examName + part.name + ".pdf"
		if out, err := exec.CommandContext(ctx, converter, "-i", source, "-o", filepath.Join(base, pdf)).CombinedOutput(); err != nil {
			return "", fmt.Errorf("%s: %w: %s", converter, err, out)
		}
		links += "<a target='_blank' href='/files/" + id + "/" + pdf + "'>" + pdf + "</a><br>"
	}
	fmt.Println("done! generated exam", id, "to", base)
	return links, nil
}

// removeOldExams deletes generated exams, the only folders with an examQuestions.md, after a day.
func removeOldExams(files string) {
	sources, _ := filepath.Glob(filepath.Join(files, "*", "examQuestions.md"))
	for _, source := range sources {
		if info, err := os.Stat(source); err == nil && time.Since(info.ModTime()) > examRetention {
			_ = os.RemoveAll(filepath.Dir(source))
		}
	}
}

func examFailed(w http.ResponseWriter, err error) {
	log.Println("exam:", err)
	http.Error(w, "the exam could not be created", http.StatusInternalServerError)
}

// newServer bounds how long and how much a client can send.
func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           http.MaxBytesHandler(handler, 1<<20),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      examTimeout + time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
}
