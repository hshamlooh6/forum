package handlers

import (
	"html/template"
	"log"
	"net/http"
)


type PageData struct {
	LoggedIn bool
	Error    string
	Email    string
	Username string
}

var templates map[string]*template.Template


func LoadTemplates() error {
	templates = make(map[string]*template.Template)

	pages := []string{"login.html", "register.html", "error.html", "index.html", "post.html", "create-post.html"}

	for _, page := range pages {
		t, err := template.ParseFiles("web/templates/layout.html", "web/templates/"+page)
		if err != nil {
			return err
		}
		templates[page] = t
	}

	return nil
}


func RenderTemplate(w http.ResponseWriter, page string, data interface{}) {
	t, ok := templates[page]
	if !ok {
		log.Println("TEMPLATE NOT FOUND:", page)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	if err := t.ExecuteTemplate(w, "layout.html", data); err != nil {
		log.Println("TEMPLATE EXECUTE ERROR:", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}
