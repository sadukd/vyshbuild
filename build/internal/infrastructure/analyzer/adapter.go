package analyzer

import "vyshbuild/build/internal/domain"

type Adapter struct{}

func (Adapter) Analyze(filename string, content []byte) []domain.Rule {
	return Analyze(filename, content)
}
