package util

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
)

type FrameReader interface {
	ReadJSON(obj interface{}) error
}

type FrameWriter interface {
	WriteJSON(obj interface{}) error
}

type FramingMode int

const (
	FramingUnknown FramingMode = iota
	FramingContentLength
	FramingNewline
)

type ContentLengthFrameReader struct {
	reader *bufio.Reader
}

func NewContentLengthFrameReader(r io.Reader) *ContentLengthFrameReader {
	return &ContentLengthFrameReader{reader: bufio.NewReader(r)}
}

func (r *ContentLengthFrameReader) ReadJSON(obj interface{}) error {
	data, err := r.ReadMessage()
	if err != nil {
		return err
	}
	return json.Unmarshal(data, obj)
}

func (r *ContentLengthFrameReader) ReadMessage() ([]byte, error) {
	contentLength := 0
	for {
		line, err := r.reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) != 2 {
				return nil, fmt.Errorf("invalid Content-Length header: %s", line)
			}
			length, err := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err != nil {
				return nil, fmt.Errorf("invalid Content-Length value: %s", parts[1])
			}
			contentLength = length
		}
	}
	if contentLength <= 0 {
		return nil, fmt.Errorf("missing Content-Length header")
	}
	body := make([]byte, contentLength)
	if _, err := io.ReadFull(r.reader, body); err != nil {
		return nil, err
	}
	return body, nil
}

type ContentLengthFrameWriter struct {
	writer io.Writer
	mu     sync.Mutex
}

func NewContentLengthFrameWriter(w io.Writer) *ContentLengthFrameWriter {
	return &ContentLengthFrameWriter{writer: w}
}

func (w *ContentLengthFrameWriter) WriteJSON(obj interface{}) error {
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return w.WriteMessage(data)
}

func (w *ContentLengthFrameWriter) WriteMessage(data []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(data))
	var frame bytes.Buffer
	frame.Grow(len(header) + len(data))
	frame.WriteString(header)
	frame.Write(data)
	n, err := w.writer.Write(frame.Bytes())
	if err != nil {
		return err
	}
	if n != frame.Len() {
		return io.ErrShortWrite
	}
	return nil
}

type NewlineFrameReader struct {
	scanner *bufio.Scanner
}

func NewNewlineFrameReader(r io.Reader) *NewlineFrameReader {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)
	return &NewlineFrameReader{scanner: scanner}
}

func (r *NewlineFrameReader) ReadJSON(obj interface{}) error {
	if !r.scanner.Scan() {
		if err := r.scanner.Err(); err != nil {
			return err
		}
		return io.EOF
	}
	return json.Unmarshal(r.scanner.Bytes(), obj)
}

type NewlineFrameWriter struct {
	writer io.Writer
	mu     sync.Mutex
}

func NewNewlineFrameWriter(w io.Writer) *NewlineFrameWriter {
	return &NewlineFrameWriter{writer: w}
}

func (w *NewlineFrameWriter) WriteJSON(obj interface{}) error {
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err = w.writer.Write(data)
	return err
}

type AutoFrameReader struct {
	reader        *bufio.Reader
	mode          FramingMode
	newlineReader *NewlineFrameReader
}

func NewAutoFrameReader(r io.Reader) *AutoFrameReader {
	return &AutoFrameReader{reader: bufio.NewReader(r)}
}

func (r *AutoFrameReader) Mode() FramingMode {
	return r.mode
}

func (r *AutoFrameReader) ReadJSON(obj interface{}) error {
	if r.mode == FramingUnknown {
		mode, err := r.detectMode()
		if err != nil {
			return err
		}
		r.mode = mode
	}

	switch r.mode {
	case FramingContentLength:
		return (&ContentLengthFrameReader{reader: r.reader}).ReadJSON(obj)
	case FramingNewline:
		if r.newlineReader == nil {
			r.newlineReader = NewNewlineFrameReader(r.reader)
		}
		return r.newlineReader.ReadJSON(obj)
	default:
		return fmt.Errorf("unsupported framing mode: %d", r.mode)
	}
}

func (r *AutoFrameReader) detectMode() (FramingMode, error) {
	for {
		b, err := r.reader.Peek(1)
		if err != nil {
			return FramingUnknown, err
		}
		switch b[0] {
		case '{', '[':
			return FramingNewline, nil
		case 'C', 'c':
			return FramingContentLength, nil
		case ' ', '\t', '\r', '\n':
			if _, err := r.reader.ReadByte(); err != nil {
				return FramingUnknown, err
			}
		default:
			return FramingUnknown, fmt.Errorf("unknown frame prefix %q", b[0])
		}
	}
}

type AutoFrameWriter struct {
	writer io.Writer
	mode   FramingMode
	mu     sync.Mutex
}

func NewAutoFrameWriter(w io.Writer) *AutoFrameWriter {
	return &AutoFrameWriter{writer: w}
}

func (w *AutoFrameWriter) SetMode(mode FramingMode) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.mode = mode
}

func (w *AutoFrameWriter) WriteJSON(obj interface{}) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch w.mode {
	case FramingContentLength:
		return NewContentLengthFrameWriter(w.writer).WriteJSON(obj)
	case FramingNewline:
		return NewNewlineFrameWriter(w.writer).WriteJSON(obj)
	default:
		return fmt.Errorf("frame writer mode not set")
	}
}
