package mcp

import (
	"context"
	"errors"
	"io"

	"github.com/pardeike/githubcodesearch/internal/util"
)

func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	reader := util.NewAutoFrameReader(in)
	writer := util.NewAutoFrameWriter(out)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		var msg Message
		if err := reader.ReadJSON(&msg); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if writerMode := reader.Mode(); writerMode != util.FramingUnknown {
			writer.SetMode(writerMode)
		}

		response := s.HandleMessage(&msg)
		if response == nil {
			continue
		}
		if err := writer.WriteJSON(response); err != nil {
			return err
		}
	}
}
