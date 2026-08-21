# Test data for the package `extract`

The below tables list the test data in this directory, their purpose and their
source. Matricula Online may change the HTML at any point of time, causing
parsing to fail. Implementation and test data would need to be updated
accordingly.

To add more:

```bash
curl -fsSL -o extract/testdata/<NAME>.html <URL>
```

Then update the tables and tests.

> [!WARNING]
> The HTML may contain (tracking) scripts and other embedded links. Do NOT trim
> those!

## Parishes

<table>
    <tr>
        <th>File name</th>
        <th>Description</th>
        <th>Source</th>
    </tr>
    <tr>
        <td><a href="./parish.html"><code>parish.html</code></a></td>
        <td>A normal parish page including description, coordinates, church registers.</td>
        <td><a href="https://data.matricula-online.eu/sl/slovenia/maribor/braslovce/">Braslovče, Nadškofija Maribor</a></td>
    </tr>
    <tr>
        <td><a href="./parish-reference-only.html"><code>parish-reference-only.html</code></a></td>
        <td>Reference-only parish: no church register table, but a description + link to the externally hosted church registers</td>
        <td><a href="https://data.matricula-online.eu/en/deutschland/muenchen/CB015/">Anzing-Mariä Geburt, München</td>
    </tr>
    <tr>
        <td><a href="./parish-paginated-table.html"><code>parish-paginated-table.html</code></a></td>
        <td>A parish page with a paginated table of church registers (it also does NOT contain coordinates).</td>
        <td><a href="https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/">Status Animarum, Münster</a></td>
    </tr>
    <tr>
        <td><a href="./parish-paginated-table-2.html"><code>parish-paginated-table-2.html</code></a></td>
        <td>Same as above, but the second page.</td>
        <td><a href="https://data.matricula-online.eu/de/deutschland/muenster/0-status-animarum/?page=2">Status Animarum, Münster</a></td>
    </tr>
    <tr>
        <td><a href="./parish-with-placeholders.html"><code>parish-with-placeholders.html</code></a></td>
        <td>A parish page containing multiple placeholder rows (church registers not (yet) available).</td>
        <td><a href="https://data.matricula-online.eu/de/oesterreich/wien/07-schottenfeld/">Schottenfeld, Wien</a></td>
    </tr>
</table>

## Church Registers

<table>
    <tr>
        <th>File name</th>
        <th>Description</th>
        <th>Source</th>
    </tr>
    <tr>
        <td><a href="./church-register.html"><code>church-register.html</code></a></td>
        <td>A normal church register in the "docview" / web viewer.</td>
        <td><a href="https://data.matricula-online.eu/en/oesterreich/wien/hoebersdorf/01-01/?pg=1">Hoebersdorf, Österreich, Taufbauch 01-01</a></td>
    </tr>
</table>

## Search

<table>
    <tr>
        <th>File name</th>
        <th>Description</th>
        <th>Source</th>
    </tr>
    <tr>
        <td><a href="./search.html"><code>search.html</code></a></td>
        <td>Search page loaded with all search results (frist page).</td>
        <td><a href="https://data.matricula-online.eu/en/suchen/?place=&diocese=&date_range=1500%2C2000">"Search for Places" (all hits)</a></td>
    </tr>
    <tr>
        <td><a href="./search-empty.html"><code>search-empty.html</code></a></td>
        <td>Empty search page where no page was yet performed.</td>
        <td><a href="https://data.matricula-online.eu/en/suchen/">"Search for Places" (empty)</a></td>
    </tr>
    <tr>
        <td><a href="./search-no-results.html"><code>search-no-results.html</code></a></td>
        <td>Search results page without any unsuccessful / no search results</td>
        <td><a href="https://data.matricula-online.eu/en/suchen/?place=abcdefg&diocese=&date_range=1500%2C2000">"Search for Places" (random search criteria)</a></td>
    </tr>
    <tr>
        <td><a href="./search-by-place.html"><code>search-by-place.html</code></a></td>
        <td>Search results for the keyword "Paderborn"; useful to test against inconsistent HTML due to injected &#60;mark&#62; tags </td>
        <td><a href="https://data.matricula-online.eu/de/suchen/?place=Paderborn&diocese=&date_range=1500%2C2000">"Search for Places" (with --place=Paderborn)</a></td>
    </tr>
</table>
