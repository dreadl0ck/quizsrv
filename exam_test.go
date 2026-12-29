package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// setupCourse loads a small course and a stand-in for the PDF converter.
func setupCourse(t *testing.T, converter string) {
	t.Helper()
	dir, bin := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "mdtopdf"), []byte("#!/bin/sh\n"+converter+"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/bin:/usr/bin")
	oldFolder, oldData := *configFolder, data
	t.Cleanup(func() { *configFolder, data = oldFolder, oldData })
	*configFolder = dir
	data = &Data{Courses: map[string]*course{"sne": {
		Info: &courseInfo{Exam: map[string]int{"crypto": 5}},
		Categories: map[string][]question{"crypto": {
			{Question: "one?", Answer: "1"}, {Question: "two?", Answer: "2"}, {Question: "How many to change a light bulb?", Answer: "3"},
		}},
	}}}
}

const copySource = `cp "$2" "$4"`

func handle(t *testing.T, handler http.HandlerFunc, query url.Values) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		handler(w, httptest.NewRequest(http.MethodGet, "/?"+query.Encode(), nil))
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the handler did not finish")
	}
	return w
}

func TestExamsFinish(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"one": genExam, "all": genAllExams, "all in one": genExamAllInOne, "categories": genExamCategories,
	} {
		for _, flagged := range []string{"", `["1"]`, `["0","1","2","7","-1","x"]`} {
			t.Run(name+" "+flagged, func(t *testing.T) {
				setupCourse(t, copySource)
				w := handle(t, handler, url.Values{"course": {"sne"}, "crypto": {flagged}})
				if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Solutions.pdf") {
					t.Fatalf("%d %s", w.Code, w.Body.String())
				}
				exams, _ := filepath.Glob(filepath.Join(*configFolder, "files", "*", "examQuestions.md"))
				if len(exams) != 1 {
					t.Fatalf("%d exams for three questions", len(exams))
				}
				text, err := os.ReadFile(exams[0])
				if err != nil || !strings.Contains(string(text), "two?") {
					t.Fatalf("question missing: %v\n%s", err, text)
				}
			})
		}
	}
}

// A 1 MB request can repeat a question 200,000 times.
func TestRepeatedQuestionsAreWrittenOnce(t *testing.T) {
	flagged := "[" + strings.TrimSuffix(strings.Repeat(`"1",`, 200_000), ",") + "]"
	for name, handler := range map[string]http.HandlerFunc{
		"one": genExam, "all": genAllExams, "all in one": genExamAllInOne, "categories": genExamCategories,
	} {
		t.Run(name, func(t *testing.T) {
			setupCourse(t, copySource)
			if w := handle(t, handler, url.Values{"course": {"sne"}, "crypto": {flagged}}); w.Code != http.StatusOK {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			exams, _ := filepath.Glob(filepath.Join(*configFolder, "files", "*", "examQuestions.md"))
			text, err := os.ReadFile(exams[0])
			if err != nil || strings.Count(string(text), "two?") != 1 {
				t.Fatalf("the question appears %d times, err %v", strings.Count(string(text), "two?"), err)
			}
		})
	}
}

func TestExamStopsWhenTheTimeIsUp(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"one": genExam, "all": genAllExams, "all in one": genExamAllInOne, "categories": genExamCategories,
	} {
		setupCourse(t, copySource)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodGet, "/?course=sne", nil).WithContext(ctx))
		exams, _ := filepath.Glob(filepath.Join(*configFolder, "files", "*"))
		if w.Code != http.StatusInternalServerError || len(exams) != 0 {
			t.Errorf("%s: %d, %d exams written", name, w.Code, len(exams))
		}
	}
}

func TestFailedExamKeepsTheServerRunning(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"one": genExam, "all": genAllExams, "all in one": genExamAllInOne, "categories": genExamCategories,
	} {
		setupCourse(t, "exit 1")
		if w := handle(t, handler, url.Values{"course": {"sne"}}); w.Code != http.StatusInternalServerError {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
}

func TestOldExamsAreRemoved(t *testing.T) {
	files := t.TempDir()
	for name, age := range map[string]time.Duration{"old": 25 * time.Hour, "new": time.Hour} {
		source := filepath.Join(files, name, "examQuestions.md")
		if err := os.MkdirAll(filepath.Dir(source), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(source, nil, 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(source, time.Now().Add(-age), time.Now().Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(files, "img"), 0755); err != nil {
		t.Fatal(err)
	}
	removeOldExams(files)
	left, _ := filepath.Glob(filepath.Join(files, "*"))
	if len(left) != 2 || !strings.HasSuffix(left[0], "img") || !strings.HasSuffix(left[1], "new") {
		t.Fatalf("left: %v", left)
	}
}

func TestQuizEndsWithoutQuestions(t *testing.T) {
	setupCourse(t, copySource)
	server := httptest.NewServer(http.HandlerFunc(connect))
	defer server.Close()
	for hello, want := range map[string]string{
		"/courses/sne/crypto;999": "congrats", // no flagged question exists
		"/courses/sne/crypto":     "index=",   // no separator
		"/courses/sne/crypto;1":   "index=1:",
	} {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/?course=sne", nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
		if err := c.WriteMessage(websocket.TextMessage, []byte(hello)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := c.ReadMessage(); err != nil { // total=
			t.Fatalf("%s: %v", hello, err)
		}
		_, first, err := c.ReadMessage()
		if err != nil || !strings.Contains(string(first), want) {
			t.Fatalf("%s: %q %v", hello, first, err)
		}
		// Going back before the first answer must not end the connection.
		if strings.HasPrefix(want, "index") {
			_ = c.WriteMessage(websocket.TextMessage, []byte("previous"))
			_ = c.WriteMessage(websocket.TextMessage, []byte("answer"))
			if _, answer, err := c.ReadMessage(); err != nil || !strings.Contains(string(answer), "index=") {
				t.Fatalf("%s: %q %v", hello, answer, err)
			}
		}
		c.Close()
	}
}
