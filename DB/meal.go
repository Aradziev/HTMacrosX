package database

import (
	"database/sql"
	"fmt"
	"time"
)

func presetInt(isPreset bool) int {
	if isPreset {
		return 1
	}
	return 0
}

func CreateMeal(name string, userID int, isPreset bool, mealDate time.Time) (int, error) {
	dateValue := ""
	if !isPreset {
		if mealDate.IsZero() {
			mealDate = time.Now()
		}
		dateValue = mealDate.Format("2006-01-02")
	}
	isPresetInt := 0
	if isPreset {
		isPresetInt = 1
	}
	res, err := sqlDB.Exec(
		`INSERT INTO meals (user_id, name, meal_date, is_preset) VALUES (?, ?, ?, ?)`,
		userID, name, dateValue, isPresetInt,
	)
	if err != nil {
		return 0, fmt.Errorf("CreateMeal: %w", err)
	}
	id, _ := res.LastInsertId()
	return int(id), nil
}

func DeleteMeal(mealID int, userID int, isPreset bool) error {
	tx, err := sqlDB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`DELETE FROM meals WHERE id = ? AND user_id = ? AND is_preset = ?`, mealID, userID, presetInt(isPreset))
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotOwned
	}
	return tx.Commit()
}

func GetMealByID(mealID int, userID int, isPreset bool) (Meal, error) {
	var model Meal
	model.ID = mealID

	rows, err := sqlDB.Query(`
		SELECT m.name, j.id, j.grams, f.name, f.protein_per_gram, f.fat_per_gram, f.carb_per_gram, f.fiber_per_gram, COALESCE(f.calorie_per_gram, 0)
		FROM meals m
		LEFT JOIN meal_items j ON j.meal_id = m.id
		LEFT JOIN foods f ON f.id = j.food_id
		WHERE m.id = ? AND m.user_id = ? AND m.is_preset = ?
	`, mealID, userID, presetInt(isPreset))
	if err != nil {
		return model, err
	}
	defer rows.Close()

	found := false
	for rows.Next() {
		found = true
		var mealName string
		var jid *int
		var grams, ppg, fpg, cpg, fibpg, cal *float64
		var fname *string
		if err := rows.Scan(&mealName, &jid, &grams, &fname, &ppg, &fpg, &cpg, &fibpg, &cal); err != nil {
			continue
		}
		model.Name = mealName
		if jid == nil {
			continue // meal has no foods yet
		}
		calVal := 0.0
		if cal != nil {
			calVal = *cal
		}
		model.Items = append(model.Items, MealItem{
			Name:   *fname,
			ItemID: *jid,
			Grams:  float32(*grams),
			Macros: macrosByGrams(makeMPGWithCal(calVal, *ppg, *fpg, *cpg, *fibpg), float32(*grams)),
		})
	}
	if !found {
		return model, ErrNotOwned
	}
	return model, nil
}

func UpdateMealName(mealID int, userID int, isPreset bool, name string) error {
	res, err := sqlDB.Exec(`UPDATE meals SET name = ? WHERE id = ? AND user_id = ? AND is_preset = ?`, name, mealID, userID, presetInt(isPreset))
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotOwned
	}
	return nil
}

func GetTemplates(userID int) []MealSummary {
	return queryMealSummaries("WHERE m.user_id = ? AND m.is_preset = 1", userID)
}

func TemplateToMeal(templateID int, userID int, mealDate time.Time) (int, error) {
	tx, err := sqlDB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var presetName string
	if err := tx.QueryRow(`SELECT name FROM meals WHERE id = ? AND user_id = ? AND is_preset = 1`, templateID, userID).Scan(&presetName); err != nil {
		return 0, ErrNotOwned
	}
	if presetName == "" {
		presetName = DefaultSavedMealName
	}

	rows, err := tx.Query(`SELECT food_id, grams FROM meal_items WHERE meal_id = ?`, templateID)
	if err != nil {
		return 0, fmt.Errorf("TemplateToMeal: %w", err)
	}
	type item struct {
		FoodID int
		Grams  float64
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.FoodID, &it.Grams); err != nil {
			continue
		}
		items = append(items, it)
	}
	rows.Close()

	if mealDate.IsZero() {
		mealDate = time.Now()
	}
	dateValue := mealDate.Format("2006-01-02")
	res, err := tx.Exec(
		`INSERT INTO meals (user_id, name, meal_date, is_preset) VALUES (?, ?, ?, 0)`,
		userID, presetName, dateValue,
	)
	if err != nil {
		return 0, fmt.Errorf("TemplateToMeal: %w", err)
	}
	mealID, _ := res.LastInsertId()

	for _, it := range items {
		if _, err := tx.Exec(`INSERT INTO meal_items (meal_id, food_id, grams) VALUES (?, ?, ?)`, mealID, it.FoodID, it.Grams); err != nil {
			return 0, fmt.Errorf("TemplateToMeal: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("TemplateToMeal: %w", err)
	}
	return int(mealID), nil
}

func ValidateMealAccess(mealID int, userID int, isPreset bool) error {
	return validateMealAccessTx(sqlDB, mealID, userID, isPreset)
}

type queryRower interface {
	QueryRow(query string, args ...any) *sql.Row
}

func validateMealAccessTx(q queryRower, mealID int, userID int, isPreset bool) error {
	var found int
	err := q.QueryRow(`SELECT 1 FROM meals WHERE id = ? AND user_id = ? AND is_preset = ?`, mealID, userID, presetInt(isPreset)).Scan(&found)
	if err != nil {
		if err == sql.ErrNoRows {
			return ErrNotOwned
		}
		return err
	}
	return nil
}
