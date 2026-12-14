package config_test

import (
	"testing"

	"base-project/internal/config"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewPortMaxValue checks that the largest valid port 65535 is accepted.
// The test fails on code where Port is int16: 65535 does not fit into int16, and New returns a parse error.
func TestNewPortMaxValue(t *testing.T) {
	t.Setenv("DB_CONN_STR", "postgres://localhost/app")
	t.Setenv("PORT", "65535")

	cfg, err := config.New()
	require.NoError(t, err)

	assert.Equal(t, uint16(65535), cfg.Port)
}

// TestNewPortNegative checks that a negative port is rejected when parsing the Port field.
// The test fails on code where Port is a signed type: -1 is parsed without an error.
func TestNewPortNegative(t *testing.T) {
	t.Setenv("DB_CONN_STR", "postgres://localhost/app")
	t.Setenv("PORT", "-1")

	_, err := config.New()

	var parseErr env.ParseError
	require.ErrorAs(t, err, &parseErr)
	assert.Equal(t, "Port", parseErr.Name)
}
