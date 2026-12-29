//go:build !windows && !linux && !darwin

package desktop

import "fmt"

func diskAvailable(string) (uint64, error) {
	return 0, fmt.Errorf("consulta de espaço indisponível nesta plataforma")
}
