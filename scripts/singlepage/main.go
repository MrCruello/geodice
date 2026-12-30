// Command singlepage writes the HTML versions of geodice to a folder.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/MrCruello/geodice/web"
)

func main() {
	for name, withMap := range map[string]bool{"geodice.html": false, "geodice-map.html": true} {
		page, err := web.Standalone(withMap)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(os.Args[1], name), []byte(page), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
