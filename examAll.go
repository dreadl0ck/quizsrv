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

func genAllExams(w http.ResponseWriter, r *http.Request) {

	rand.Seed(time.Now().UnixNano())

	var (
		output   string
		indexMap = map[string]int{}
		numExams int
	)

	err := r.ParseForm()
	if err != nil {
		fmt.Println(err)
	}
	fmt.Println("mkexam ALL", r.RemoteAddr, r.UserAgent())

	// generate exams until all questions have been used
	for {
		var (
			examQuestions strings.Builder
			examSolutions strings.Builder
			count         int
			written       int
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

		var freeSpace int

		for c, n := range cou.Info.Exam {
			var (
				category = cou.Categories[strings.ToLower(c)]
				index    = indexMap[strings.ToLower(c)]
				val      = r.FormValue(c)
				flagged  []string
			)

			fmt.Println("index >= len(category)", index, len(category))
			if index >= len(category) {
				freeSpace += len(category)
				continue
			}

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

			// the flagged questions once, otherwise the next unused ones without the light bulb jokes
			selected := flaggedQuestions(category, flagged)
			if len(flagged) > 0 {
				index = len(category)
			}
			for ; index < len(category) && len(selected) < n+freeSpace; index++ {
				if !strings.Contains(category[index].Question, "light bulb") {
					selected = append(selected, index)
				}
			}
			written += len(selected)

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

			// update index
			indexMap[strings.ToLower(c)] = index
			fmt.Println("update index", strings.ToLower(c), index)
		}

		// every question has been used
		if written == 0 {
			break
		}

		numExams++
		links, err := writeExam(r.Context(), id, strings.ToUpper(courseID)+"-Exam-"+strconv.Itoa(numExams)+"-", examQuestions.String(), examSolutions.String())
		if err != nil {
			examFailed(w, err)
			return
		}
		output += links
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(output))
}
