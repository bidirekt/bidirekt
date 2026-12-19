package database_test

import (
	"bytes"
	"log"
	"net"
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const databasePassword = "s3cr3t"

const packetDroppingAddress = "10.255.255.1:5432"

func closedPortAddress(t *testing.T) string {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	return address
}

func databaseURL(address string) string {
	return "postgres://broker:" + databasePassword + "@" + address + "/broker?sslmode=disable"
}

func TestOpen_MalformedDatabaseURLFailsWithoutConnecting(t *testing.T) {
	_, err := database.Open("postgres://broker:"+databasePassword+"@localhost:notaport/broker", 1)

	require.ErrorContains(t, err, "invalid BIDIREKT_DATABASE_URL")
	assert.NotContains(t, err.Error(), databasePassword)
}

func TestOpen_ClosedPortWithOneAttemptReturnsError(t *testing.T) {
	url := databaseURL(closedPortAddress(t))

	_, err := database.Open(url, 1)

	assert.ErrorContains(t, err, "database not ready")
}

func TestOpen_LogsEveryAttemptAndPausesBetweenThem(t *testing.T) {
	var logged bytes.Buffer
	previousOutput := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(previousOutput) })

	url := databaseURL(closedPortAddress(t))

	started := time.Now()
	_, err := database.Open(url, 2)

	require.Error(t, err)
	assert.GreaterOrEqual(t, time.Since(started), 2*time.Second)
	assert.Contains(t, logged.String(), "database not ready (attempt 1/2): ")
	assert.Contains(t, logged.String(), "database not ready (attempt 2/2): ")
}

func TestOpen_PacketDroppingHostGivesUpWithinTheAttemptTimeout(t *testing.T) {
	url := databaseURL(packetDroppingAddress)

	started := time.Now()
	_, err := database.Open(url, 1)

	require.Error(t, err)
	assert.Less(t, time.Since(started), 7*time.Second)
}

func TestOpen_ConnectTimeoutInTheURLBoundsTheAttempt(t *testing.T) {
	url := databaseURL(packetDroppingAddress) + "&connect_timeout=1"

	started := time.Now()
	_, err := database.Open(url, 1)

	require.Error(t, err)
	assert.Less(t, time.Since(started), 3*time.Second)
}
