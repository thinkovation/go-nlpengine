// Command nlp-demo runs an NLP++ analyzer over text from the command line or
// stdin and prints its JSON output (or stream output if there is no JSON).
//
//	echo "Call me at (555) 123-4567" | nlp-demo -a telephone
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	nlpengine "github.com/thinkovation/go-nlpengine"
)

func main() {
	analyzer := flag.String("a", "telephone", "analyzer name")
	flag.Parse()

	var text string
	if flag.NArg() > 0 {
		text = strings.Join(flag.Args(), " ") + "\n"
	} else {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			log.Fatal(err)
		}
		text = string(b)
	}

	e, err := nlpengine.New()
	if err != nil {
		log.Fatal(err)
	}
	defer e.Close()

	res, err := e.Analyze(*analyzer, text)
	if err != nil {
		log.Fatal(err)
	}
	if res.OutputJSON == nil {
		fmt.Print(res.OutputText)
		return
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, res.OutputJSON, "", "  "); err != nil {
		os.Stdout.Write(res.OutputJSON)
		return
	}
	fmt.Println(buf.String())
}
