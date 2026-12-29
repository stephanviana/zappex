// package-rules is a development packaging command. Distributed installations
// use zappex.exe --library package instead.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"zappex/internal/librarycli"
)

func main() {
	directory := flag.String("directory", "creative-rules", "Pasta das instruções")
	file := flag.String("file", "", "Arquivo ZIP de destino")
	flag.Parse()
	if *file == "" {
		fmt.Fprintln(os.Stderr, "informe --file para o ZIP de destino")
		os.Exit(1)
	}
	result, err := librarycli.Run(librarycli.Options{Action: "package", Directory: *directory, File: *file})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err = json.NewEncoder(os.Stdout).Encode(result); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
