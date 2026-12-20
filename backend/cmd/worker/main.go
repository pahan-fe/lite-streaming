package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/pahan-fe/lite-streaming/backend/internal/config"
	"github.com/pahan-fe/lite-streaming/backend/internal/queue"
	"github.com/pahan-fe/lite-streaming/backend/internal/repository"
	"github.com/pahan-fe/lite-streaming/backend/internal/storage"
	"github.com/pahan-fe/lite-streaming/backend/internal/transcoder"
)

const maxParallelUploads = 4

func uploadSegment(ctx context.Context, str *storage.S3Storage, hlsDir, hlsKey, name string) error {
	segmentPath := hlsDir + "/" + name

	segmentFile, readErr := os.Open(segmentPath)
	if readErr != nil {
		return fmt.Errorf("Failed to read segment: %w", readErr)
	}
	defer segmentFile.Close()

	var ext string
	if strings.HasSuffix(name, ".m3u8") {
		ext = "application/vnd.apple.mpegurl"
	} else {
		ext = "video/mp2t"
	}

	fileInfo, fileInfoErr := segmentFile.Stat()
	if fileInfoErr != nil {
		return fmt.Errorf("Failed to get fileInfo: %w", fileInfoErr)
	}

	uploadErr := str.Upload(ctx, hlsKey+"/"+name, segmentFile, ext, fileInfo.Size())
	if uploadErr != nil {
		return fmt.Errorf("Failed to upload segment: %w", uploadErr)
	}

	return nil
}

func processMessage(ctx context.Context, body []byte, repo *repository.VideoRepository, str *storage.S3Storage, tc *transcoder.Transcoder) (err error) {
	var videoId string
	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(
				ctx,
				"panic in processMessage",
				"err", r,
				"video_id", videoId,
			)
			if videoId != "" {
				updateFailedStatesErr := repo.UpdateStatus(ctx, videoId, "failed")
				if updateFailedStatesErr != nil {
					slog.ErrorContext(ctx, "Failed to set failed status", "err", updateFailedStatesErr, "video_id", videoId)
				}
			}
			err = fmt.Errorf("panic: %v", r)
		}
	}()

	var task map[string]string

	unmarshalErr := json.Unmarshal(body, &task)
	if unmarshalErr != nil {
		return fmt.Errorf("Failed to parse message: %w", unmarshalErr)
	}

	tmpDir, tmpDirErr := os.MkdirTemp("", "transcode-")
	if tmpDirErr != nil {
		return fmt.Errorf("Failed to create temporary directory: %w", tmpDirErr)
	}
	defer os.RemoveAll(tmpDir)

	videoId = task["video_id"]
	defer func() {
		if err != nil {
			updateFailedStatesErr := repo.UpdateStatus(ctx, videoId, "failed")
			if updateFailedStatesErr != nil {
				slog.ErrorContext(ctx, "Failed to set failed status", "err", updateFailedStatesErr, "video_id", videoId)
			}
		}
	}()

	video, videoErr := repo.GetByID(ctx, videoId)
	if videoErr != nil {
		return fmt.Errorf("Failed to get video by ID: %w", videoErr)
	}

	reader, originVideoErr := str.Get(ctx, video.S3RawKey)
	if originVideoErr != nil {
		return fmt.Errorf("Failed to get origin video: %w", originVideoErr)
	}
	defer reader.Close()

	updateStatusErr := repo.UpdateStatus(ctx, video.ID, "processing")
	if updateStatusErr != nil {
		return fmt.Errorf("Failed to set processing status: %w", updateStatusErr)
	}

	var inputPath = tmpDir + "/input.mp4"

	inputFile, inputFileErr := os.Create(inputPath)
	if inputFileErr != nil {
		return fmt.Errorf("Failed temp file creation: %w", inputFileErr)
	}

	_, copyErr := io.Copy(inputFile, reader)
	if copyErr != nil {
		inputFile.Close()
		return fmt.Errorf("Failed writing to temp file: %w", copyErr)
	}

	if closeErr := inputFile.Close(); closeErr != nil {
		return fmt.Errorf("Failed closing file: %w", closeErr)
	}

	var hlsDir = tmpDir + "/hls"
	transcodeErr := tc.TranscodeToHLS(ctx, inputPath, hlsDir)
	if transcodeErr != nil {
		return fmt.Errorf("Failed to transcode video: %w", transcodeErr)
	}

	segments, segmentsErr := os.ReadDir(hlsDir)
	if segmentsErr != nil {
		return fmt.Errorf("Failed to read temporary directory: %w", segmentsErr)
	}

	var hlsKey = "videos/" + videoId + "/hls"

	var wg sync.WaitGroup
	sem := make(chan struct{}, maxParallelUploads)

	uploadCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	for _, segment := range segments {
		if uploadCtx.Err() != nil {
			break
		}

		sem <- struct{}{}

		wg.Go(func() {
			defer func() {
				<-sem
			}()
			defer func() {
				if r := recover(); r != nil {
					cancel(fmt.Errorf("panic uploading %s: %v", segment.Name(), r))
				}
			}()

			err := uploadSegment(uploadCtx, str, hlsDir, hlsKey, segment.Name())
			if err != nil {
				cancel(err)
			}
		})
	}
	wg.Wait()

	if cause := context.Cause(uploadCtx); cause != nil {
		return cause
	}

	updateReadyStatusErr := repo.MarkReady(ctx, video.ID, hlsKey)
	if updateReadyStatusErr != nil {
		return fmt.Errorf("Failed to update ready status: %w", updateReadyStatusErr)
	}

	return nil
}

func handleMessage(ctx context.Context, msg amqp.Delivery, repo *repository.VideoRepository, str *storage.S3Storage, tc *transcoder.Transcoder) {
	msgCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	err := processMessage(msgCtx, msg.Body, repo, str, tc)

	if err != nil {
		turnOf := ctx.Err()
		if turnOf != nil {
			slog.InfoContext(ctx, "shutdown: message requeued", "err", turnOf)
			msg.Nack(false, true)
		} else {
			slog.ErrorContext(
				ctx,
				"Failed to process message",
				"err", err,
			)
			msg.Nack(false, false)
		}
	} else {
		msg.Ack(false)
	}
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()

	db, err := sqlx.Connect("postgres", cfg.DatabaseURL)
	if err != nil {
		slog.Error("Failed to connect to database", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	str, storageErr := storage.NewS3Storage(&cfg)
	if storageErr != nil {
		slog.Error("Failed to initialize storage", "err", storageErr)
		os.Exit(1)
	}

	mq, queueErr := queue.NewRabbitMQ(&cfg)
	if queueErr != nil {
		slog.Error("Failed to initialize queue", "err", queueErr)
		os.Exit(1)
	}
	defer mq.Close()

	repo := repository.NewVideoRepository(db)
	tc := transcoder.NewTranscoder()

	msgs, consumeErr := mq.Consume(ctx, "transcode")
	if consumeErr != nil {
		slog.Error("Failed to consume queue", "err", consumeErr)
		os.Exit(1)
	}

	for {
		select {
		case msg, ok := <-msgs:
			if !ok {
				slog.Error("message channel closed")
				return
			}
			handleMessage(ctx, msg, repo, str, tc)
		case <-ctx.Done():
			slog.Info("shutting down worker")
			return
		}
	}
}
