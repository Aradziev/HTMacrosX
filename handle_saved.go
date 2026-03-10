package main

import (
	"context"
	db "myapp/DB"
	"myapp/view"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v4"
)

func registerSavedRoutes(e *echo.Echo) {
	e.GET("/saved/", savedFoodsPage, validate)
	e.GET("/saved/foods", savedFoodsSearch, validate)
	e.GET("/saved/meals", savedMealsPage, validate)
	e.POST("/saved/food/:id/add-today", addFoodToToday, validate)
	e.POST("/saved/food/:id/add-meal", addFoodToSavedMeal, validate)
}

func savedFoodsPage(c echo.Context) error {
	userID := c.Get(ctxUserID).(int)
	foods := db.FoodSearch("", userID)
	savedMeals := db.SumMacrosByID(db.GetTemplates(userID))
	nav := view.NavBack(userID, "/", "Saved")
	content := view.SavedFoodsContent(foods, savedMeals)
	return view.Full(nav, content).Render(context.Background(), c.Response().Writer)
}

func savedFoodsSearch(c echo.Context) error {
	userID := c.Get(ctxUserID).(int)
	search := c.FormValue("search")
	foods := db.FoodSearch(search, userID)
	savedMeals := db.SumMacrosByID(db.GetTemplates(userID))
	return view.FoodsListPartial(foods, savedMeals).Render(context.Background(), c.Response().Writer)
}

func savedMealsPage(c echo.Context) error {
	userID := c.Get(ctxUserID).(int)
	savedMeals := db.SumMacrosByID(db.GetTemplates(userID))
	nav := view.NavBack(userID, "/", "Saved")
	content := view.SavedMealsContent(savedMeals)
	return view.Full(nav, content).Render(context.Background(), c.Response().Writer)
}

func addFoodToToday(c echo.Context) error {
	userID := c.Get(ctxUserID).(int)
	foodID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	grams, err := parsePositiveFloat(c.FormValue("grams"), "Grams")
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	foodName, err := db.GetFoodName(foodID, userID)
	if err != nil {
		return handleDBErr(c, err)
	}
	mealID, err := db.CreateMeal(foodName, userID, false, time.Now())
	if err != nil {
		return handleDBErr(c, err)
	}
	if err := db.CreateMealItem(mealID, foodID, grams, userID, false); err != nil {
		return handleDBErr(c, err)
	}
	c.Response().Header().Set("HX-Location", "/")
	return c.NoContent(http.StatusOK)
}

func addFoodToSavedMeal(c echo.Context) error {
	userID := c.Get(ctxUserID).(int)
	foodID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	mealID, err := strconv.Atoi(c.FormValue("mealID"))
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	grams, err := parsePositiveFloat(c.FormValue("grams"), "Grams")
	if err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	if err := db.CreateMealItem(mealID, foodID, grams, userID, true); err != nil {
		return handleDBErr(c, err)
	}
	c.Response().Header().Set("HX-Location", "/saved/meals")
	return c.NoContent(http.StatusOK)
}
