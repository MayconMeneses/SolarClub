// Package migrations embute as migrations Goose do schema de negócio.
// As tabelas internas do River não ficam aqui: usam o migrator do próprio River (docs/adr/0002).
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
