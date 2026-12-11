package main

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"golang.org/x/net/websocket"
)

const vncViewPrefix = "/vnc-view/"

func serveVNCView(w http.ResponseWriter, r *http.Request) {
	id, suffix := splitRequestPath(r.URL.Path)
	sess, ok := sessions.Get(id)
	if !ok || suffix != "/" || sess.HostPort.VNC == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	websocket.Handler(vncView).ServeHTTP(w, r)
}

func vncView(socket *websocket.Conn) {
	defer socket.Close()
	id, suffix := splitRequestPath(socket.Request().URL.Path)
	sess, ok := sessions.Get(id)
	if !ok || suffix != "/" || sess.HostPort.VNC == "" {
		return
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	target, err := dialer.DialContext(socket.Request().Context(), "tcp", sess.HostPort.VNC)
	if err != nil {
		return
	}
	defer target.Close()
	stop := context.AfterFunc(sess.StreamContext, func() {
		_ = target.Close()
		_ = socket.Close()
	})
	defer stop()
	socket.PayloadType = websocket.BinaryFrame
	deadline := time.Now().Add(8 * time.Second)
	_ = target.SetDeadline(deadline)
	_ = socket.SetDeadline(deadline)
	if err := viewHandshake(socket, target); err != nil {
		return
	}
	init, err := relayFrame(socket, target, 24)
	if err != nil || init[4] != 32 || init[7] != 1 || binary.BigEndian.Uint32(init[20:]) > 65536 {
		return
	}
	if _, err := relayFrame(socket, target, int(binary.BigEndian.Uint32(init[20:]))); err != nil {
		return
	}
	_ = target.SetDeadline(time.Time{})
	_ = socket.SetDeadline(time.Time{})
	// A spectator does not extend the browser session's idle timeout.
	go func() {
		_ = filterViewOutput(socket, target)
		_ = socket.Close()
	}()
	_ = filterViewInput(target, socket)
}

func relayFrame(dst io.Writer, src io.Reader, size int) ([]byte, error) {
	data := make([]byte, size)
	if _, err := io.ReadFull(src, data); err != nil {
		return nil, err
	}
	_, err := dst.Write(data)
	return data, err
}

func viewHandshake(client, server io.ReadWriter) error {
	version, err := relayFrame(client, server, 12)
	if err != nil || string(version) != "RFB 003.008\n" {
		return errors.New("view-only VNC requires RFB 3.8")
	}
	version, err = relayFrame(server, client, 12)
	if err != nil || string(version) != "RFB 003.008\n" {
		return errors.New("unsupported VNC viewer protocol")
	}
	var count [1]byte
	if _, err := io.ReadFull(server, count[:]); err != nil || count[0] == 0 {
		return errors.New("VNC server offered no security types")
	}
	offered := make([]byte, int(count[0]))
	if _, err := io.ReadFull(server, offered); err != nil {
		return err
	}
	var selected byte
	for _, kind := range []byte{2, 1} {
		for _, offer := range offered {
			if offer == kind && selected == 0 {
				selected = kind
			}
		}
	}
	if selected == 0 {
		return errors.New("unsupported VNC security type")
	}
	if _, err := client.Write([]byte{1, selected}); err != nil {
		return err
	}
	var choice [1]byte
	if _, err := io.ReadFull(client, choice[:]); err != nil || choice[0] != selected {
		return errors.New("unexpected VNC security selection")
	}
	if _, err := server.Write(choice[:]); err != nil {
		return err
	}
	if selected == 2 {
		if _, err := relayFrame(client, server, 16); err != nil {
			return err
		}
		if _, err := relayFrame(server, client, 16); err != nil {
			return err
		}
	}
	status, err := relayFrame(client, server, 4)
	if err != nil || binary.BigEndian.Uint32(status) != 0 {
		return errors.New("VNC authentication failed")
	}
	// Force shared access so a spectator cannot disconnect the operator's viewer.
	if _, err := io.ReadFull(client, choice[:]); err != nil {
		return err
	}
	_, err = server.Write([]byte{1})
	return err
}

func filterViewInput(dst io.Writer, src io.Reader) error {
	var kind [1]byte
	for {
		if _, err := io.ReadFull(src, kind[:]); err != nil {
			return err
		}
		switch kind[0] {
		case 0, 3: // SetPixelFormat, FramebufferUpdateRequest.
			size := 9
			if kind[0] == 0 {
				size = 19
			}
			body := make([]byte, size+1)
			body[0] = kind[0]
			if _, err := io.ReadFull(src, body[1:]); err != nil {
				return err
			}
			if kind[0] == 0 && (body[4] != 32 || body[7] != 1) {
				return errors.New("view-only VNC requires 32-bit true color")
			}
			if _, err := dst.Write(body); err != nil {
				return err
			}
		case 2: // SetEncodings. Advertise only display encodings used by the viewer.
			var header [3]byte
			if _, err := io.ReadFull(src, header[:]); err != nil {
				return err
			}
			count := int(binary.BigEndian.Uint16(header[1:]))
			if count > 256 {
				return errors.New("too many VNC encodings")
			}
			encodings := make([]byte, count*4)
			if _, err := io.ReadFull(src, encodings); err != nil {
				return err
			}
			safe := []byte{2, 0, 0, 0}
			for i := 0; i < len(encodings); i += 4 {
				switch int32(binary.BigEndian.Uint32(encodings[i:])) {
				case 0, 1:
					safe = append(safe, encodings[i:i+4]...)
				}
			}
			binary.BigEndian.PutUint16(safe[2:4], uint16((len(safe)-4)/4))
			if _, err := dst.Write(safe); err != nil {
				return err
			}
		case 4, 5: // KeyEvent and PointerEvent.
			size := int64(5)
			if kind[0] == 4 {
				size = 7
			}
			if _, err := io.CopyN(io.Discard, src, size); err != nil {
				return err
			}
		case 6: // ClientCutText.
			var header [7]byte
			if _, err := io.ReadFull(src, header[:]); err != nil {
				return err
			}
			size := binary.BigEndian.Uint32(header[3:])
			if size > 1<<20 {
				return errors.New("VNC clipboard message too large")
			}
			if _, err := io.CopyN(io.Discard, src, int64(size)); err != nil {
				return err
			}
		default:
			return errors.New("unsupported view-only VNC client message")
		}
	}
}

func filterViewOutput(dst io.Writer, src io.Reader) error {
	var kind [1]byte
	for {
		if _, err := io.ReadFull(src, kind[:]); err != nil {
			return err
		}
		switch kind[0] {
		case 0: // FramebufferUpdate: only Raw and CopyRect were negotiated.
			if _, err := dst.Write(kind[:]); err != nil {
				return err
			}
			header, err := relayFrame(dst, src, 3)
			if err != nil {
				return err
			}
			count := binary.BigEndian.Uint16(header[1:])
			for i := uint16(0); i < count; i++ {
				rect, err := relayFrame(dst, src, 12)
				if err != nil {
					return err
				}
				var length int64
				switch binary.BigEndian.Uint32(rect[8:]) {
				case 0:
					length = int64(binary.BigEndian.Uint16(rect[4:])) * int64(binary.BigEndian.Uint16(rect[6:])) * 4
				case 1:
					length = 4
				default:
					return errors.New("unexpected view-only VNC encoding")
				}
				if length > 64<<20 {
					return errors.New("VNC rectangle exceeds size limit")
				}
				if _, err := io.CopyN(dst, src, length); err != nil {
					return err
				}
			}
		case 2: // Bell: nothing to forward.
		case 3: // ServerCutText: viewers must not receive the remote clipboard.
			var header [7]byte
			if _, err := io.ReadFull(src, header[:]); err != nil {
				return err
			}
			size := binary.BigEndian.Uint32(header[3:])
			if size > 1<<20 {
				return errors.New("VNC clipboard message too large")
			}
			if _, err := io.CopyN(io.Discard, src, int64(size)); err != nil {
				return err
			}
		default:
			return errors.New("unsupported view-only VNC server message")
		}
	}
}
