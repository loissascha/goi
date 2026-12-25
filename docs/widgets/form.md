# Form and SubmitButton

[Widgets](README.md) · `Form(id string, layout func(*goi.UI)) bool` · `SubmitButton(id, label string, style ...goi.ButtonStyle)`

Handle the result of `Form` once, after all fields have processed their input. Clicking the submit button, pressing Enter in an editable [TextField](text-field.md), and confirming with Done all run the same code.

```go
if u.Form("login", func(f *goi.UI) {
    f.TextField("server", "Server", &server)
    f.TextField("user", "Username", &user)
    f.TextField("password", "Password", &password, goi.TextFieldOptions{Password: true})
    f.Disabled(user == "" || password == "", func(b *goi.UI) {
        b.SubmitButton("sign-in", "Sign in", b.PrimaryButton())
    })
}) {
    signIn(server, user, password)
}
```

Declare one submit button per form. Omitting or disabling it blocks submission. The button may precede the fields. `TextField` still returns true on Enter, so use only the form result to trigger the action. Validate the values in your application.

```go
if u.Form("library", func(f *goi.UI) {
    row := f.Split(goi.Flex(1), goi.Fixed(90))
    row[0].TextField("query", "Search library", &query)
    row[1].SubmitButton("find", "Search")
}) {
    search(query)
}
```

`Form` adds no spacing and reserves its own ID. Child IDs stay unchanged; use `Scope` for repeated groups. Nested forms handle their own submissions. Ordinary buttons keep their actions regardless of style. Enter in a text area inserts a newline; numeric controls keep their commit behavior.

Android and iOS request **Next** for intermediate fields and **Done** for the last one. Next follows declaration order within the form, skipping disabled and read-only fields, buttons and other forms. Hardware Tab keeps its usual order. On Android TV, Select opens the editor and Back leaves editing without submitting.

See [Tasks](../../examples/todo/main.go) for a responsive row and [Preferences](../../examples/preferences/main.go) for validation and a separate reset button.
