package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dreadl0ck/cryptoutils"
)

func genExamAllInOne(w http.ResponseWriter, r *http.Request) {

	rand.Seed(time.Now().UnixNano())

	var (
		examQuestions strings.Builder
		examSolutions strings.Builder
		count         int
	)

	id, err := cryptoutils.RandomString(10)
	if err != nil {
		examFailed(w, err)
		return
	}

	id = strings.TrimSuffix(id, "==")
	courseID := strings.ToLower(r.FormValue("course"))

	cou, ok := data.Courses[courseID]
	if !ok {
		http.Error(w, "invalid course id", http.StatusBadRequest)
		return
	}

	// write header
	examQuestions.WriteString("# " + strings.ToUpper(courseID) + " Test Exam" + "\n")
	examQuestions.WriteString("\n> ID: " + id + "\n\n")

	examSolutions.WriteString("# " + strings.ToUpper(courseID) + " Test Exam Solution" + "\n")
	examSolutions.WriteString("\n> ID: " + id + "\n\n")

	err = r.ParseForm()
	if err != nil {
		fmt.Println(err)
	}

	fmt.Println("mkexam", r.RemoteAddr, r.UserAgent())

	for c := range cou.Info.Exam {
		var (
			category = cou.Categories[strings.ToLower(c)]
			val      = r.FormValue(c)
			flagged  []string
		)

		if len(category) == 0 {
			continue
		}

		if val != "" && val != "[]" {
			err = json.Unmarshal([]byte(val), &flagged)
			if err != nil {
				fmt.Println(err)
			}
			fmt.Println("will only include", len(flagged), "questions for category", c)

			flagged = shuffle(flagged)
		}

		// write category
		examQuestions.WriteString("\n### " + strings.ToUpper(c) + "\n")
		examSolutions.WriteString("\n### " + strings.ToUpper(c) + "\n")

		if c == "history" {
			count++
			// always add a quote for history part
			for q, author := range cou.Info.Quotes {
				// skip CIA joke for exam questions
				if strings.HasPrefix(q, "CIA") {
					continue
				}
				examQuestions.WriteString(strconv.Itoa(count) + ") Name the author of the following quote and explain his intentions:  \n")
				examQuestions.WriteString("    \n")
				examQuestions.WriteString("    " + q + "\n")
				examQuestions.WriteString("    \n\n")

				examSolutions.WriteString(strconv.Itoa(count) + ") Name the author of the following quote and explain his intentions:  \n")
				examSolutions.WriteString("    \n")
				examSolutions.WriteString("    " + q + "\n")
				examSolutions.WriteString("    \n")
				examSolutions.WriteString("    " + author)
				examSolutions.WriteString("    \n")
				break
			}
		}

		selected := randomQuestions(category, len(category))
		if len(flagged) > 0 {
			selected = flaggedQuestions(category, flagged)
			selected = selected[:min(len(selected), len(category))]
		}

		// write questions
		for _, current := range selected {
			if err := r.Context().Err(); err != nil {
				examFailed(w, err)
				return
			}
			count++

			examQuestions.WriteString(strconv.Itoa(count) + ") " + fixLinks(category[current].Question))
			examQuestions.WriteString("    \n")

			examSolutions.WriteString(strconv.Itoa(count) + ") " + fixLinks(category[current].Question))
			examSolutions.WriteString("    \n")

			var res string
			for _, line := range strings.Split(category[current].Answer, "\n") {
				res = fixLinks(line)
				if strings.HasPrefix(res, "!") {
					examSolutions.WriteString(fixLinks(line))
				} else {
					examSolutions.WriteString("    " + fixLinks(line))
				}
			}

		}
	}

	links, err := writeExam(r.Context(), id, strings.ToUpper(courseID)+"-Exam-AllInOne-", examQuestions.String(), examSolutions.String())
	if err != nil {
		examFailed(w, err)
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(links))
}
