package schedule

import (
	"net/url"
	"strings"
	"unicode/utf8"

	m "github.com/letsssgooo/StudApp/internal/entity/schedule"
)

const (
	unspecifiedFormat = "unspecified"
	offlineFormat     = "offline"
	onlineFormat      = "online"
	maxTopic          = 200
	maxRoom           = 100
	maxAddress        = 300
	maxMeetingURL     = 2048
	maxDescription    = 2000
)

func validateInfo(info *m.LessonInfo, legacy bool) bool {
	info.Topic = strings.TrimSpace(info.Topic)
	info.Room = strings.TrimSpace(info.Room)
	info.Address = strings.TrimSpace(info.Address)
	info.MeetingURL = strings.TrimSpace(info.MeetingURL)
	info.Description = strings.TrimSpace(info.Description)
	if legacy && info.Type == "" && info.Format == "" {
		info.Type, info.Format = unspecifiedFormat, unspecifiedFormat
	}
	switch info.Type {
	case "lecture", "seminar", "practice", "laboratory", "consultation", "credit", "exam":
	case unspecifiedFormat:
		if !legacy || info.Format != unspecifiedFormat {
			return false
		}
	default:
		return false
	}
	if utf8.RuneCountInString(info.Topic) > maxTopic || utf8.RuneCountInString(info.Room) > maxRoom ||
		utf8.RuneCountInString(info.Address) > maxAddress || utf8.RuneCountInString(info.MeetingURL) > maxMeetingURL ||
		utf8.RuneCountInString(info.Description) > maxDescription {
		return false
	}
	switch info.Format {
	case offlineFormat:
		return info.Room != "" && info.Address != "" && info.MeetingURL == ""
	case onlineFormat:
		if info.Room != "" || info.Address != "" {
			return false
		}
		if info.MeetingURL == "" {
			return true
		}
		address, err := url.Parse(info.MeetingURL)
		return err == nil && (address.Scheme == "https" || address.Scheme == "http") && address.Hostname() != "" && address.User == nil
	case unspecifiedFormat:
		return legacy && info.Type == unspecifiedFormat && info.Room == "" && info.Address == "" && info.MeetingURL == ""
	}
	return false
}

// Тип зачета и экзамена меняет только администратор.
func validateTeacherEdit(current m.LessonInfo, info *m.LessonInfo) error {
	if info.Format == unspecifiedFormat &&
		(current.Format != unspecifiedFormat || info.Room != "" || info.Address != "" || info.MeetingURL != "") {
		return ErrInvalid
	}
	if info.Type != current.Type {
		switch info.Type {
		case "lecture", "seminar", "practice", "laboratory", "consultation":
		default:
			return ErrForbidden
		}
		if current.Type == "credit" || current.Type == "exam" {
			return ErrForbidden
		}
	}
	// Старые занятия могут иметь незаполненный тип или формат.
	validated := *info
	if validated.Type == unspecifiedFormat {
		validated.Type = "lecture"
	}
	if validated.Format == unspecifiedFormat {
		validated.Format = onlineFormat
	}
	if !validateInfo(&validated, false) {
		return ErrInvalid
	}
	info.Topic, info.Description = validated.Topic, validated.Description
	info.Room, info.Address, info.MeetingURL = validated.Room, validated.Address, validated.MeetingURL
	return nil
}
