sqlx
----
This is an attempt at a compile time static SQL analyzer for go, similar to the very
cool https://github.com/launchbadge/sqlx

To give it a try, first install the binary:

    go install github.com/yobert/sqlx@latest

Then in your project, write a query like this:

    for row, err := range sqlx.Query("select thing from stuff;") {
        if err != nil {
            return err
        }
        fmt.Println("row is a nice struct with a real type:", *row.thing)
    }

And then before doing go build, transform it:

    sqlx ./...

Give it a whirl! This is an early prototype. Lots to do to make it viable.
