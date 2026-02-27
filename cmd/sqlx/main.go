package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go/ast"
	"go/format"
	"go/token"
	"go/types"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/tools/go/packages"
)

// soon
//"github.com/cockroachdb/cockroachdb-parser/pkg/sql/parser"

const magicname = "sqlx.go"

type Struct struct {
	name   string
	fields []Field
}

type Field struct {
	name string
	typ  string
}

type PkgRun struct {
	changed  bool
	next     int
	writestr string
}

func (pkgrun *PkgRun) newName() string {
	pkgrun.next++
	return fmt.Sprintf("sqlx_query_%x", pkgrun.next)
}

type FileRun struct {
	pkgrun  *PkgRun
	db      *pgxpool.Pool
	ctx     context.Context
	file    *ast.File
	changed bool
	err     error
}

type Printer struct {
	filerun *FileRun
	info    *types.Info
	depth   int
}

var (
	funre     = regexp.MustCompile(`^sqlx_query_([a-zA-Z0-9]+)$`)
	badsqlerr = errors.New("third argument must be an SQL string literal")
)

func analyze(filerun *FileRun, callexpr *ast.CallExpr) error {

	newname := filerun.pkgrun.newName()
	callexpr.Fun = ast.NewIdent(newname)
	filerun.changed = true

	if len(callexpr.Args) < 3 {
		return badsqlerr
	}
	sqlarg, ok := callexpr.Args[2].(*ast.BasicLit)
	if !ok {
		return badsqlerr
	}
	if sqlarg.Kind != token.STRING {
		return badsqlerr
	}
	sql, err := strconv.Unquote(sqlarg.Value)
	if err != nil {
		return badsqlerr
	}

	//fmt.Println(sql)

	// PARSE IT?
	// stmts, err := parser.Parse(sql)
	// if err != nil {
	// 	return err
	// }
	// for _, stmt := range stmts {
	// 	fmt.Printf("%#v\n", stmt)
	// }

	rows, err := filerun.db.Query(filerun.ctx, sql)
	if err != nil {
		return err
	}
	defer rows.Close()

	typemap := map[uint32]string{
		pgtype.Int4OID:        "int32",
		pgtype.TextOID:        "string",
		pgtype.TimestamptzOID: "time.Time",
	}

	structname := newname + "_row"
	structstr := "type " + structname + " struct {\n"
	funcstr := "func " + newname + "(ctx context.Context, db *pgxpool.Pool, sql string) func(func(" + structname + `, error) bool) {
	rows, err := db.Query(ctx, sql)
	return func(yield func(` + structname + `, error) bool) {
		if err != nil {
			yield(` + structname + `{}, err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var dest ` + structname + `
			if scanerr := rows.Scan(`

	for i, field := range rows.FieldDescriptions() {
		t, ok := typemap[field.DataTypeOID]
		if !ok {
			return fmt.Errorf("Field %#v has unhandled type OID %d", field.Name, field.DataTypeOID)
		}
		structstr += "\t" + field.Name + " *" + t + "\n"
		if i > 0 {
			funcstr += ", "
		}
		funcstr += "&dest." + field.Name
	}

	structstr += "}\n\n"
	funcstr += `); scanerr != nil {
				yield(` + structname + `{}, scanerr)
				return
			}
			y := yield(dest, nil)
			if !y {
				return
			}
		}
		if finalerr := rows.Err(); finalerr != nil {
			yield(` + structname + `{}, finalerr)
		}
	}
}

`

	filerun.pkgrun.writestr += structstr
	filerun.pkgrun.writestr += funcstr

	return nil
}

func (p *Printer) Visit(node ast.Node) ast.Visitor {
	if node == nil {
		return nil
	}
	if p.filerun.err != nil {
		return nil
	}

	// Does it look like an sqlx.Query call?
	callexpr, ok := node.(*ast.CallExpr)
	if ok {
		selectorexpr, ok := callexpr.Fun.(*ast.SelectorExpr)
		if ok {
			x, ok := selectorexpr.X.(*ast.Ident)
			if ok {
				if x.Name == "sqlx" && selectorexpr.Sel.Name == "Query" {
					if err := analyze(p.filerun, callexpr); err != nil {
						p.filerun.err = err
						return nil
					}
				}
			}
		} else {
			// match existing sqlx_query_xxxx calls
			ident, ok := callexpr.Fun.(*ast.Ident)
			if ok && funre.MatchString(ident.Name) {
				if err := analyze(p.filerun, callexpr); err != nil {
					p.filerun.err = err
					return nil
				}
			}
		}
	}

	return &Printer{filerun: p.filerun, info: p.info, depth: p.depth + 1}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	flag.Parse()

	cfg := &packages.Config{Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax}
	pkgs, err := packages.Load(cfg, flag.Args()...)
	if err != nil {
		return err
	}

	//packages.PrintErrors(pkgs)

	ctx := context.Background()
	if err := godotenv.Load(); err != nil {
		return fmt.Errorf("load .env: %w", err)
	}
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("pgxpool: %w", err)
	}
	defer db.Close()

	for _, pkg := range pkgs {
		pkgrun := &PkgRun{}

		var fileruns []*FileRun

		for _, file := range pkg.Syntax {
			pos := pkg.Fset.Position(file.FileStart)
			if strings.HasSuffix(pos.Filename, filepath.Join("", magicname)) {
				continue
			}

			filerun := &FileRun{pkgrun: pkgrun, db: db, ctx: ctx, file: file}
			fileruns = append(fileruns, filerun)

			printer := &Printer{filerun: filerun, info: pkg.TypesInfo}
			ast.Walk(printer, file)
			if filerun.err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}

		for _, filerun := range fileruns {
			if filerun.changed {
				pkgrun.changed = true

				pos := pkg.Fset.Position(filerun.file.FileStart)
				newname := pos.Filename + "_sqlx_new"
				if err := writenew(newname, pkg.Fset, filerun.file); err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				if err := os.Rename(newname, pos.Filename); err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				fmt.Println(pos.Filename)
			}
		}

		if pkgrun.changed {
			magicpath := filepath.Join(pkg.Dir, magicname)
			if err := os.WriteFile(magicpath, []byte(`package `+pkg.Name+`

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DO NOT EDIT THIS FILE
// It will get blown away by the next sqlx run.

var _ = time.Parse

`+pkgrun.writestr), 0644); err != nil {
				return err
			}
			fmt.Println(magicpath)
		}
	}

	return nil
}

func writenew(newname string, fset *token.FileSet, file *ast.File) error {
	fh, err := os.Create(newname)
	if err != nil {
		return err
	}
	defer fh.Close()
	if err := format.Node(fh, fset, file); err != nil {
		return err
	}
	return fh.Close()
}
