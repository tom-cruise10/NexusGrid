package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func TestMockViewOnlyVNCInput(t *testing.T) {
	update := []byte{3, 1, 0, 0, 0, 0, 0, 1, 0, 1}
	clipboard := []byte{6, 0, 0, 0, 0, 0, 0, 4, 't', 'e', 'x', 't'}
	keysAndPointer := []byte{4, 1, 0, 0, 0, 0, 0, 65, 5, 1, 0, 10, 0, 10}
	encodings := []byte{2, 0, 0, 2, 0, 0, 0, 0, 0xff, 0xff, 0xfe, 0xcc}
	input := bytes.Join([][]byte{clipboard, keysAndPointer, encodings, update}, nil)
	var output bytes.Buffer
	if err := filterViewInput(&output, bytes.NewReader(input)); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	want := append([]byte{2, 0, 0, 1, 0, 0, 0, 0}, update...)
	if !bytes.Equal(output.Bytes(), want) {
		t.Fatalf("unexpected forwarded input: %v", output.Bytes())
	}
	output.Reset()
	if err := filterViewInput(&output, bytes.NewReader([]byte{251})); err == nil || output.Len() != 0 {
		t.Fatal("unknown input message did not fail closed")
	}
}

func TestMockViewOnlyVNCOutput(t *testing.T) {
	clipboard := []byte{3, 0, 0, 0, 0, 0, 0, 6, 's', 'e', 'c', 'r', 'e', 't'}
	frame := []byte{0, 0, 0, 1}
	rect := make([]byte, 12)
	binary.BigEndian.PutUint16(rect[4:], 1)
	binary.BigEndian.PutUint16(rect[6:], 1)
	frame = append(frame, rect...)
	frame = append(frame, 1, 2, 3, 4)
	var output bytes.Buffer
	if err := filterViewOutput(&output, bytes.NewReader(append(clipboard, frame...))); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if !bytes.Equal(output.Bytes(), frame) {
		t.Fatal("mock frame was not relayed or remote clipboard leaked")
	}
}

func TestMockVNCViewForcesSharedConnection(t *testing.T) {
	const version = "RFB 003.008\n"
	var toClient, toServer bytes.Buffer
	client := struct {
		io.Reader
		io.Writer
	}{bytes.NewReader(append([]byte(version), 1, 0)), &toClient}
	server := struct {
		io.Reader
		io.Writer
	}{bytes.NewReader(append([]byte(version), 1, 1, 0, 0, 0, 0)), &toServer}
	if err := viewHandshake(client, server); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(toServer.Bytes(), append([]byte(version), 1, 1)) {
		t.Fatal("view client was allowed to request an exclusive VNC connection")
	}
}
