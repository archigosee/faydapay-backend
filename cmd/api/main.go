package main

import (
    "fmt"
    "net/http"
)

func main() {
    // A placeholder for our Fayda Verification endpoint
    http.HandleFunc("/v1/auth/fayda", func(w http.ResponseWriter, r *http.Request) {
        fmt.Fprint(w, "FaydaPay API: Ready for e-KYC integration")
    })

    fmt.Println("🚀 FaydaPay Backend starting on :8080...")
    if err := http.ListenAndServe(":8080", nil); err != nil {
        panic(err)
    }
}