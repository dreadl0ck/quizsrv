package main

import (
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// quizIdleTimeout closes connections whose visitor has gone.
const quizIdleTimeout = 2 * time.Hour

func connect(w http.ResponseWriter, r *http.Request) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Print("upgrade:", err)
		return
	}
	defer c.Close()
	c.SetReadLimit(1 << 16)
	c.SetReadDeadline(time.Now().Add(30 * time.Second))

	_, helloMsg, err := c.ReadMessage()
	if err != nil {
		log.Println("read:", err)
		return
	}

	var (
		location, flags, _ = strings.Cut(string(helloMsg), ";")
		flagged            = strings.Split(flags, ",")
		courseName         = r.FormValue("course")
	)

	fmt.Println("flagged", flagged)
	fmt.Println("courseName", courseName)

	cou, ok := data.Courses[strings.ToLower(courseName)]
	if !ok {
		c.WriteMessage(websocket.TextMessage, []byte("index=XXX:invalid course name"))
		c.Close()
		return
	}

	var catName = strings.ToLower(filepath.Base(location))
	fmt.Println("received categoryName", catName)

	var (
		category      = cou.Categories[catName]
		done          = initDoneSlice(category, flagged)
		previousIndex int
	)

	if len(category) == 0 {
		c.Close()
		return
	}

	c.WriteMessage(websocket.TextMessage, []byte("total="+strconv.Itoa(len(category)-len(done))))

	fmt.Println(len(category), filepath.Base(location), location)

	current, ok := nextQuestion(category, done)
	if !ok {
		writeDone(c, r)
		return
	}

	writeQuestion(c, category, current)

	for {
		c.SetReadDeadline(time.Now().Add(quizIdleTimeout))
		_, message, err := c.ReadMessage()
		if err != nil {
			log.Println(r.RemoteAddr, "read:", err)
			break
		}
		log.Println(r.RemoteAddr, "recv:", string(message))

		if len(done) == len(category) {
			writeDone(c, r)
			return
		}

		switch string(message) {
		case "next":

			if previousIndex == 0 {
				done = append(done, current)

				if len(done) == len(category) {
					writeDone(c, r)
					return
				}
			}

			if previousIndex > 0 {

				previousIndex--

				if previousIndex == 0 {
					current, _ = nextQuestion(category, done)
				} else {
					current = done[len(done)-previousIndex]
				}

			} else {
				current, _ = nextQuestion(category, done)
			}

			writeQuestion(c, category, current)

		case "answer":
			writeAnswer(c, category, current)

		case "previous":

			if len(done) > 0 && len(done)-previousIndex+1 >= 0 {

				previousIndex++

				// last entry in done was the previous question
				index := len(done) - previousIndex

				// handle last question
				if index < 0 {
					index = 0
				}
				current = done[index]

				writeQuestion(c, category, current)
			}
		}
	}
}
