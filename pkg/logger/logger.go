package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Logger struct {
	file      *os.File
	logChan   chan string
	closeChan chan struct{}
	wg        sync.WaitGroup
	lock      sync.Mutex
}

var (
	globalLogger *Logger
	once         sync.Once
	initMu       sync.Mutex
)

func InitLogger(logFile string) error {
	initMu.Lock()
	defer initMu.Unlock()

	var err error
	once.Do(func() {
		globalLogger, err = NewLogger(logFile)
	})
	return err
}

func NewLogger(logFile string) (*Logger, error) {
	l := &Logger{
		logChan:   make(chan string, 10000),
		closeChan: make(chan struct{}),
	}

	if logFile != "" {
		err := os.MkdirAll(filepath.Dir(logFile), 0755)
		if err != nil {
			return nil, fmt.Errorf("failed to create log directory: %w", err)
		}

		file, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return nil, fmt.Errorf("failed to open log file: %w", err)
		}
		l.file = file
	}

	l.wg.Add(1)
	go l.asyncWriter()

	return l, nil
}

func (l *Logger) asyncWriter() {
	defer l.wg.Done()

	for {
		select {
		case msg, ok := <-l.logChan:
			if !ok {
				if l.file != nil {
					l.file.Sync()
				}
				return
			}
			if l.file != nil {
				l.file.WriteString(msg + "\n")
			}
			fmt.Println(msg)
		case <-l.closeChan:
			for {
				select {
				case msg := <-l.logChan:
					if l.file != nil {
						l.file.WriteString(msg + "\n")
					}
					fmt.Println(msg)
				default:
					if l.file != nil {
						l.file.Sync()
					}
					return
				}
			}
		}
	}
}

func (l *Logger) write(level string, format string, v ...interface{}) {
	msg := fmt.Sprintf(format, v...)
	timestamp := time.Now().Format("2006-01-02 15:04:05.000000")
	fullMsg := fmt.Sprintf("[%s] [%s] %s", timestamp, level, msg)

	select {
	case l.logChan <- fullMsg:
	default:
	}
}

func (l *Logger) Debug(format string, v ...interface{}) {
	l.write("DEBUG", format, v...)
}

func (l *Logger) Info(format string, v ...interface{}) {
	l.write("INFO", format, v...)
}

func (l *Logger) Warn(format string, v ...interface{}) {
	l.write("WARN", format, v...)
}

func (l *Logger) Error(format string, v ...interface{}) {
	l.write("ERROR", format, v...)
}

func (l *Logger) Close() {
	close(l.closeChan)
	l.wg.Wait()

	if l.file != nil {
		l.file.Close()
	}
}

func Debug(format string, v ...interface{}) {
	if globalLogger != nil {
		globalLogger.Debug(format, v...)
	} else {
		timestamp := time.Now().Format("2006-01-02 15:04:05.000000")
		fmt.Printf("[%s] [DEBUG] %s\n", timestamp, fmt.Sprintf(format, v...))
	}
}

func Info(format string, v ...interface{}) {
	if globalLogger != nil {
		globalLogger.Info(format, v...)
	} else {
		timestamp := time.Now().Format("2006-01-02 15:04:05.000000")
		fmt.Printf("[%s] [INFO] %s\n", timestamp, fmt.Sprintf(format, v...))
	}
}

func Warn(format string, v ...interface{}) {
	if globalLogger != nil {
		globalLogger.Warn(format, v...)
	} else {
		timestamp := time.Now().Format("2006-01-02 15:04:05.000000")
		fmt.Printf("[%s] [WARN] %s\n", timestamp, fmt.Sprintf(format, v...))
	}
}

func Error(format string, v ...interface{}) {
	if globalLogger != nil {
		globalLogger.Error(format, v...)
	} else {
		timestamp := time.Now().Format("2006-01-02 15:04:05.000000")
		fmt.Printf("[%s] [ERROR] %s\n", timestamp, fmt.Sprintf(format, v...))
	}
}

func Close() {
	if globalLogger != nil {
		globalLogger.Close()
	}
}
