package models

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"gorm.io/gorm"
)

// Query values include addresses and password hashes, so neither logs nor
// traces may hold them.
func TestQueryValuesStayOutOfLogsAndTraces(t *testing.T) {
	ConnectDatabase()
	spans := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	var logs bytes.Buffer
	db, err := gorm.Open(DB.Dialector, &gorm.Config{Logger: queryLogger(&logs)})
	require.NoError(t, err)
	require.NoError(t, db.Use(queryTracing()))

	const secret = "someone-private@example.com"
	var user User
	err = db.Where("email = ?", secret).Take(&user).Error
	require.True(t, errors.Is(err, gorm.ErrRecordNotFound))
	require.Empty(t, logs.String(), "a missing row isn't logged")

	require.Error(t, db.Exec("SELECT ? FROM missing_table", secret).Error)
	db.Logger.Trace(t.Context(), time.Now().Add(-time.Second), func() (string, int64) { return "SELECT $1", 1 }, nil)
	require.Contains(t, logs.String(), "missing_table")
	require.NotContains(t, logs.String(), secret)

	require.NotEmpty(t, spans.Ended())
	for _, span := range spans.Ended() {
		for _, attr := range span.Attributes() {
			require.NotContains(t, attr.Value.Emit(), secret)
		}
	}
}
