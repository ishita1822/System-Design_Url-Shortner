package main

import (
	"fmt"
	"math/rand"
)

func Interview() error {
	for {
		fmt.Println(" Choose below numbers for the task")

		fmt.Println("1. Create a short URL from a long URL")
		fmt.Println("2. Retrieve a short URL by its ID")
		fmt.Println("3. Create user")
		fmt.Println("4. Get all long URL to short URL mappings")
		fmt.Println("5. Get short URL list by userid")
		fmt.Println("6. Get long URL from a short URL")
		fmt.Println("7. Exit")

		fmt.Print("Enter your choice: ")

		var todo string
		fmt.Scan(&todo)

		switch todo {
		case "1":
			err := createShortURLFlow()
			if err != nil {
				fmt.Println("Error:", err)
			}
		case "2":
			err := getShortUrlSFlow()
			if err != nil {
				fmt.Println("Error:", err)
			}
		case "3":
			err := createUserFlow()
			if err != nil {
				fmt.Println("Error:", err)
			}
		case "4":
			err := getMappingForLongToShortUrlFlow()
			if err != nil {
				fmt.Println("Error:", err)
			}
		case "5":
			err := getShortURLListByUserIdFlow()
			if err != nil {
				fmt.Println("Error:", err)
			}
		case "6":
			err := getLongURLFromShortURLFlow()
			if err != nil {
				fmt.Println("Error:", err)
			}
		case "7":
			fmt.Println("Exiting...")
			return nil
		default:
			fmt.Println("Invalid choice")
		}
		fmt.Println()
	}
}

var users []string
var shortUrls []string
var mapUsertoShortURL = make(map[string][]string)
var mapLongToShortURL = make(map[string]string)

func createShortURLFlow() error {
	// check if user exists
	userID, err := getUserID()
	if err != nil {
		return fmt.Errorf("user not found")
	}

	var longURL string
	fmt.Print("Enter a long URL: ")
	fmt.Scan(&longURL)

	shortURL, err := createShortURL(longURL, userID)
	if err != nil {
		return fmt.Errorf("failed to create short URL: %v", err)
	}

	fmt.Printf("Short URL: %s\n", shortURL)
	return nil
}

func getUserID() (string, error) {
	var userID string
	fmt.Print("Enter user ID: ")
	fmt.Scan(&userID)

	for _, i := range users {
		if i == userID {
			return userID, nil
		}
	}

	return "", fmt.Errorf("user not found")
}

func createShortURL(longURL string, userID string) (string, error) {

	// code to generate a short URL from the long URL (e.g., using a hash or a random string or base64 encoding)
	shortURL := randomString(7)

	// Fix: check if code already exists in map
	for {
		shortURL = randomString(7)
		if _, exists := mapLongToShortURL[shortURL]; !exists {
			break // unique code found
		}
	}

	// add the short URL to the map of userID to short URLs
	mapUsertoShortURL[userID] = append(mapUsertoShortURL[userID], shortURL)
	mapLongToShortURL[longURL] = shortURL
	shortUrls = append(shortUrls, shortURL)

	return shortURL, nil
}

func randomString(length int) string {
	chars := "abcdefghijklmnopqrstuvwxyz0123456789"
	result := ""
	for i := 0; i < length; i++ {
		result += string(chars[rand.Intn(len(chars))])
	}
	return result
}

// Add other function stubs
func getShortUrlSFlow() error {
	fmt.Println("Short URLs:")
	for _, url := range shortUrls {
		fmt.Print(", ", url)
	}
	return nil
}

func createUserFlow() error {
	var userID string
	fmt.Print("Enter a new user ID: ")
	fmt.Scan(&userID)

	if doesUserExists(userID) {
		return fmt.Errorf("user already exists")
	}

	users = append(users, userID)
	fmt.Printf("User %s created successfully\n", userID)

	return nil
}

func doesUserExists(userID string) bool {
	for _, id := range users {
		if id == userID {
			return true
		}
	}
	return false
}

func getMappingForLongToShortUrlFlow() error {
	if len(mapLongToShortURL) == 0 {
		fmt.Println("No mappings found")
		return nil
	}

	for longURL, shortURL := range mapLongToShortURL {
		fmt.Printf("%s -> %s\n", longURL, shortURL)
	}
	return nil
}

func getShortURLListByUserIdFlow() error {
	var userID string
	fmt.Print("Enter user ID: ")
	fmt.Scan(&userID)

	// fetch the list of short URLs for the given user ID from the map
	shortUrls, exists := mapUsertoShortURL[userID]
	if !exists {
		return fmt.Errorf("no short URLs found for user %s", userID)
	}
	for _, url := range shortUrls {
		fmt.Println(url)
	}

	return nil
}

func getLongURLFromShortURLFlow() error {
	var shortURL string
	fmt.Print("Enter a short URL: ")
	fmt.Scan(&shortURL)

	for longURL, sURL := range mapLongToShortURL {
		if sURL == shortURL {
			fmt.Printf("Long URL: %s\n", longURL)
			return nil
		}
	}

	return fmt.Errorf("long URL not found for short URL %s", shortURL)
}
