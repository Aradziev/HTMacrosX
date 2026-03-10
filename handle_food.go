package main

import (
	"context"
	"errors"
	"fmt"
	db "myapp/DB"
	"myapp/view"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
)

func registerFoodRoutes(e *echo.Echo) {
	e.POST("/food", createFood, validate)
	e.DELETE("/food/:id", deleteFood, validate)
}

func foodSearch(c echo.Context) error {
	userID := c.Get(ctxUserID).(int)
	search := c.FormValue("search")
	foods := db.FoodSearch(search, userID)
	searchPath, joinPrefix, querySuffix, targetType, targetID, dateUnix := foodSearchPaths(c)

	var backURL string
	if c.Param("id") == newMealParam {
		backURL = overviewPath(requestedMealDate(c))
	} else {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			return c.NoContent(http.StatusBadRequest)
		}
		backURL = editPath(c, id)
	}
	nav := view.NavBack(userID, backURL, "Ingredients")
	scanURL := scanURLForFoodSearch(c)
	searchResult := view.FoodSearch(foods, searchPath, joinPrefix, querySuffix, targetType, targetID, dateUnix, scanURL)
	component := view.Full(nav, searchResult)
	return component.Render(context.Background(), c.Response().Writer)
}

func createFood(c echo.Context) error {
	userID := c.Get(ctxUserID).(int)
	name := strings.TrimSpace(c.FormValue("name"))
	parseMacro := parseNonNegativeFloat
	if c.FormValue("allowNegatives") == "1" {
		parseMacro = parseAnyFloat
	}
	fat, err := parseMacro(c.FormValue("fat"), "Fat")
	if err != nil {
		c.Response().Header().Set("HX-Reswap", "none")
		return view.FoodFeedbackOOB(err.Error()).Render(context.Background(), c.Response().Writer)
	}
	carb, err := parseMacro(c.FormValue("carb"), "Carbs")
	if err != nil {
		c.Response().Header().Set("HX-Reswap", "none")
		return view.FoodFeedbackOOB(err.Error()).Render(context.Background(), c.Response().Writer)
	}
	fiber, err := parseMacro(c.FormValue("fiber"), "Fiber")
	if err != nil {
		c.Response().Header().Set("HX-Reswap", "none")
		return view.FoodFeedbackOOB(err.Error()).Render(context.Background(), c.Response().Writer)
	}
	protein, err := parseMacro(c.FormValue("protein"), "Protein")
	if err != nil {
		c.Response().Header().Set("HX-Reswap", "none")
		return view.FoodFeedbackOOB(err.Error()).Render(context.Background(), c.Response().Writer)
	}
	// per_g is the reference portion the macros were entered for.
	// Falls back to "grams" for the existing AddFoodForm which uses a single field.
	perGRaw := c.FormValue("per_g")
	if perGRaw == "" {
		perGRaw = c.FormValue("grams")
	}
	perG, err := parsePositiveFloat(perGRaw, "Per (g)")
	if err != nil {
		c.Response().Header().Set("HX-Reswap", "none")
		return view.FoodFeedbackOOB(err.Error()).Render(context.Background(), c.Response().Writer)
	}
	// serving_size_g is how much gets added to the meal. Defaults to per_g.
	servingGrams := perG
	if raw := c.FormValue("serving_size_g"); raw != "" {
		servingGrams, err = parsePositiveFloat(raw, "Serving size")
		if err != nil {
			c.Response().Header().Set("HX-Reswap", "none")
			return view.FoodFeedbackOOB(err.Error()).Render(context.Background(), c.Response().Writer)
		}
	}
	calories, err := parseMacro(c.FormValue("calories"), "Calories")
	if err != nil {
		c.Response().Header().Set("HX-Reswap", "none")
		return view.FoodFeedbackOOB(err.Error()).Render(context.Background(), c.Response().Writer)
	}
	if name == "" {
		c.Response().Header().Set("HX-Reswap", "none")
		return view.FoodFeedbackOOB("Name is required").Render(context.Background(), c.Response().Writer)
	}

	targetType := c.FormValue("targetType")
	targetID := c.FormValue("targetID")
	if c.FormValue("autoAdd") == "1" && targetType != "" && targetID != "" {
		mealDate := requestedMealDate(c)
		if unix := parseDateUnixValue(c.FormValue("dateUnix")); unix != 0 {
			mealDate = time.Unix(unix, 0)
		}
		mealID, err := createAndAddFoodByTarget(userID, targetType, targetID, name, fat, carb, fiber, protein, perG, calories, servingGrams, mealDate)
		if err != nil {
			return handleDBErr(c, err)
		}
		c.Response().Header().Set("HX-Replace-Url", editPathForType(mealID, targetType))
		c.Response().Header().Set("HX-Retarget", "body")
		c.Response().Header().Set("HX-Reswap", "innerHTML")
		return renderMealEditForType(c, mealID, targetType == "template")
	}

	if _, err := db.CreateFood(name, fat, carb, fiber, protein, perG, calories, userID); err != nil {
		return c.NoContent(http.StatusInternalServerError)
	}

	foods := db.FoodSearch("", userID)
	joinPrefix := c.FormValue("joinPrefix")
	querySuffix := c.FormValue("querySuffix")
	component := view.FoodSearchResults(foods, joinPrefix, querySuffix)
	if err := component.Render(context.Background(), c.Response().Writer); err != nil {
		return err
	}
	return view.FoodFeedbackOOB("").Render(context.Background(), c.Response().Writer)
}

func deleteFood(c echo.Context) error {
	userID := c.Get(ctxUserID).(int)
	foodID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	if err := db.DeleteFood(foodID, userID); err != nil {
		if errors.Is(err, db.ErrFoodInUse) {
			c.Response().Header().Set("HX-Reswap", "none")
			return view.FoodFeedbackOOB("Can't delete this ingredient while it's used in meals or saved meals").Render(context.Background(), c.Response().Writer)
		}
		return handleDBErr(c, err)
	}
	if err := view.FoodFeedbackOOB("").Render(context.Background(), c.Response().Writer); err != nil {
		return err
	}
	return c.NoContent(http.StatusOK)
}

func foodSearchPaths(c echo.Context) (string, string, string, string, string, int64) {
	basePath := c.Request().URL.Path
	querySuffix := querySuffixForDate(c)
	targetType := "meal"
	if strings.HasPrefix(basePath, "/template/") {
		targetType = "template"
	}
	return basePath + querySuffix, strings.TrimSuffix(basePath, "food_search") + "join/", querySuffix, targetType, c.Param("id"), queryDateUnix(c)
}

func parsePositiveFloat(raw string, label string) (float64, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", label)
	}
	if value <= 0 {
		return 0, fmt.Errorf("%s must be greater than 0", label)
	}
	return value, nil
}

func parseNonNegativeFloat(raw string, label string) (float64, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", label)
	}
	if value < 0 {
		return 0, fmt.Errorf("%s cannot be negative", label)
	}
	return value, nil
}

func parseDateUnixValue(raw string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	return parsed
}

func parseAnyFloat(raw string, label string) (float64, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", label)
	}
	return value, nil
}

func scanURLForFoodSearch(c echo.Context) string {
	mealIDStr := c.Param("id")
	dateUnix := queryDateUnix(c)
	isTemplate := strings.HasPrefix(c.Request().URL.Path, "/template/")

	if mealIDStr == newMealParam {
		if dateUnix != 0 {
			return fmt.Sprintf("/scan?date=%d", dateUnix)
		}
		return "/scan"
	}
	mealID, err := strconv.Atoi(mealIDStr)
	if err != nil {
		return "/scan"
	}
	if isTemplate {
		return fmt.Sprintf("/scan?meal=%d&type=template", mealID)
	}
	if dateUnix != 0 {
		return fmt.Sprintf("/scan?meal=%d&date=%d", mealID, dateUnix)
	}
	return fmt.Sprintf("/scan?meal=%d", mealID)
}
