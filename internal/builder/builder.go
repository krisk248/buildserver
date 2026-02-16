package builder

import (
	"context"
	"fmt"
	"log/slog"

	"buildserver/internal/config"
)

type Builder interface {
	Build(ctx context.Context, component *config.Component, logger *slog.Logger) error
	Type() string
}

var registry = make(map[string]Builder)

func Register(builder Builder) {
	registry[builder.Type()] = builder
}

func Get(projectType string) (Builder, error) {
	builder, ok := registry[projectType]
	if !ok {
		return nil, fmt.Errorf("no builder registered for type: %s", projectType)
	}
	return builder, nil
}

func init() {
	Register(&AngularBuilder{})
	Register(&GulpBuilder{})
	Register(&MavenBuilder{})
	Register(&CustomBuilder{})
}
