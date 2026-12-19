package schedule

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	m "github.com/letsssgooo/StudApp/internal/entity/schedule"
)

const (
	maxSlots   = 20
	slotLayout = "15:04"
)

var defaultSlots = []m.Slot{
	{Number: 1, StartsAt: "08:00", EndsAt: "09:20"},
	{Number: 2, StartsAt: "09:30", EndsAt: "10:50"},
	{Number: 3, StartsAt: "11:10", EndsAt: "12:30"},
	{Number: 4, StartsAt: "13:00", EndsAt: "14:20"},
	{Number: 5, StartsAt: "14:40", EndsAt: "16:00"},
	{Number: 6, StartsAt: "16:20", EndsAt: "17:40"},
	{Number: 7, StartsAt: "18:10", EndsAt: "19:30"},
	{Number: 8, StartsAt: "19:40", EndsAt: "21:00"},
}

type slotReader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func readSlots(ctx context.Context, db slotReader, institutionID int64) ([]m.Slot, error) {
	rows, err := db.Query(ctx, `SELECT number, left(starts_at::text,5), left(ends_at::text,5)
        FROM schedule_slots WHERE institution_id=$1 ORDER BY number`, institutionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	slots := []m.Slot{}
	for rows.Next() {
		var slot m.Slot
		if err := rows.Scan(&slot.Number, &slot.StartsAt, &slot.EndsAt); err != nil {
			return nil, err
		}
		slots = append(slots, slot)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(slots) == 0 {
		return append([]m.Slot(nil), defaultSlots...), nil
	}
	return slots, nil
}

func slotsValid(slots []m.Slot) bool {
	if len(slots) == 0 || len(slots) > maxSlots {
		return false
	}
	previousEnd := ""
	for i, slot := range slots {
		start, startErr := time.Parse(slotLayout, slot.StartsAt)
		end, endErr := time.Parse(slotLayout, slot.EndsAt)
		if slot.Number != i+1 || startErr != nil || endErr != nil ||
			start.Format(slotLayout) != slot.StartsAt || end.Format(slotLayout) != slot.EndsAt ||
			!end.After(start) || slot.StartsAt < previousEnd {
			return false
		}
		previousEnd = slot.EndsAt
	}
	return true
}

func (r *Repository) SaveSlots(ctx context.Context, a m.Actor, slots []m.Slot) (m.SlotSettings, error) {
	result := m.SlotSettings{Slots: slots}
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// Исключительная блокировка согласует смену сетки с созданием и переносом занятий.
		var one int
		if err := tx.QueryRow(ctx, "SELECT 1 FROM institutions WHERE id=$1 FOR UPDATE", a.InstitutionID).Scan(&one); err != nil {
			return err
		}
		if err := requireAdmin(ctx, tx, a); err != nil {
			return err
		}
		if !slotsValid(slots) {
			return ErrInvalid
		}
		if _, err := tx.Exec(ctx, "DELETE FROM schedule_slots WHERE institution_id=$1", a.InstitutionID); err != nil {
			return err
		}
		for _, slot := range slots {
			if _, err := tx.Exec(ctx, `INSERT INTO schedule_slots(institution_id,number,starts_at,ends_at)
                VALUES($1,$2,$3::text::time,$4::text::time)`, a.InstitutionID, slot.Number, slot.StartsAt, slot.EndsAt); err != nil {
				return err
			}
		}
		return nil
	})
	return result, err
}

func pairForInterval(ctx context.Context, tx pgx.Tx, institutionID int64, start, end time.Time) (*int, error) {
	var zoneName string
	if err := tx.QueryRow(ctx, "SELECT time_zone FROM institutions WHERE id=$1", institutionID).Scan(&zoneName); err != nil {
		return nil, err
	}
	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		return nil, err
	}
	start, end = start.In(zone), end.In(zone)
	if start.Format(time.DateOnly) != end.Format(time.DateOnly) ||
		start.Second() != 0 || end.Second() != 0 || start.Nanosecond() != 0 || end.Nanosecond() != 0 {
		return nil, nil
	}
	slots, err := readSlots(ctx, tx, institutionID)
	if err != nil {
		return nil, err
	}
	for _, slot := range slots {
		if slot.StartsAt == start.Format(slotLayout) && slot.EndsAt == end.Format(slotLayout) {
			return &slot.Number, nil
		}
	}
	return nil, nil
}
