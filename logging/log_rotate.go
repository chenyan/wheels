package logging

import (
	"os"
	"sync"
	"time"
)

const (
	// WhenMinutely 分钟级
	WhenMinutely = 1
	// WhenHourly 小时级
	WhenHourly = 2
	// WhenDaily 天级
	WhenDaily = 3
)

var (
	// LogFileNameDailyFormat 天级文件名模式
	LogFileNameDailyFormat = "2006-01-02"
	// LogFileNameHourlyFormat 小时级文件名模式
	LogFileNameHourlyFormat = "2006-01-02T15"
	// LogFileNameMinutelyFormat 分钟级文件名模式
	LogFileNameMinutelyFormat = "2006-01-02T15:04"
)

var (
	FileNameFormats = map[int]string{
		WhenMinutely: LogFileNameMinutelyFormat,
		WhenHourly:   LogFileNameHourlyFormat,
		WhenDaily:    LogFileNameDailyFormat,
	}
)

// TimedRotatingFile implement io.Writer
//
//	时间切分文件, 不能多进程使用
type TimedRotatingFile struct {
	mu       sync.Mutex
	fp       *os.File
	when     int
	path     string
	format   string
	lastTime time.Time
}

func periodDuration(when int) time.Duration {
	switch when {
	case WhenMinutely:
		return time.Minute
	case WhenHourly:
		return time.Hour
	case WhenDaily:
		return 24 * time.Hour
	default:
		return 24 * time.Hour
	}
}

// NewTimedRotatingFile 创建时间切分的文件
func NewTimedRotatingFile(path string, when int, format string) (*TimedRotatingFile, error) {
	fp, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0666)
	if err != nil {
		return nil, err
	}

	lastTime := time.Now()
	if fi, err := fp.Stat(); err == nil && fi.Size() > 0 {
		mt := fi.ModTime()
		if mt.Format(format) != lastTime.Format(format) {
			// 文件最后写入时间不在当前周期，需要归档
			fp.Close()
			os.Rename(path, path+"."+mt.Format(format))
			fp, err = os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0666)
			if err != nil {
				return nil, err
			}
		}
		lastTime = mt
	}

	return &TimedRotatingFile{fp: fp, when: when, lastTime: lastTime, path: path, format: format}, nil
}

// NewDailyRotatingFile 创建按天切分的文件
func NewDailyRotatingFile(path string) (*TimedRotatingFile, error) {
	return NewTimedRotatingFile(path, WhenDaily, LogFileNameDailyFormat)
}

// NewHourlyRotatingFile 创建按小时切分的文件
func NewHourlyRotatingFile(path string) (*TimedRotatingFile, error) {
	return NewTimedRotatingFile(path, WhenHourly, LogFileNameHourlyFormat)
}

// Write 文件写入
func (trf *TimedRotatingFile) Write(buf []byte) (int, error) {
	trf.mu.Lock()
	defer trf.mu.Unlock()

	now := time.Now()
	// 使用格式化后的时间字符串比较，准确判断是否跨周期
	if now.Format(trf.format) != trf.lastTime.Format(trf.format) {
		// 归档旧文件：使用上一周期的名称
		oldLast := trf.lastTime
		trf.lastTime = now

		if err := trf.fp.Close(); err != nil {
			return 0, err
		}
		if err := os.Rename(trf.path, trf.path+"."+oldLast.Format(trf.format)); err != nil {
			return 0, err
		}
		fp, err := os.OpenFile(trf.path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0666)
		if err != nil {
			return 0, err
		}
		trf.fp = fp

		// 处理跨多周期场景：数据中间隔了多个周期，继续归档空周期文件
		cur := oldLast.Add(periodDuration(trf.when))
		for cur.Format(trf.format) != now.Format(trf.format) {
			// 创建空文件表示中间周期（无数据）
			f, err := os.Create(trf.path + "." + cur.Format(trf.format))
			if err != nil {
				return 0, err
			}
			f.Close()
			cur = cur.Add(periodDuration(trf.when))
		}
	}

	return trf.fp.Write(buf)
}

// Close 关闭文件
func (trf *TimedRotatingFile) Close() error {
	trf.mu.Lock()
	defer trf.mu.Unlock()
	return trf.fp.Close()
}
