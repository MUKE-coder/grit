import Link from 'next/link'
import { ArrowLeft, ArrowRight } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DocsShell } from '@/components/docs/shell'
import { CodeBlock } from '@/components/code-block'
import { getDocMetadata } from '@/config/docs-metadata'

export const metadata = getDocMetadata('/docs/ai-workflows/app-mcp')

export default function AppAsMCPPage() {
  return (
    <DocsShell>
      <div className="mb-10">
        <span className="tag-mono text-accent/80 mb-3 block">AI Workflows</span>
        <h1 className="text-4xl font-bold tracking-tight mb-4">Your app as an MCP server</h1>
        <p className="text-lg text-muted-foreground leading-relaxed">
          Every Grit project can answer an agent over the Model Context Protocol, and can answer
          the people who work in it from a panel in the admin. Both run on the same tools, which
          are your own API routes, called through your own router with your own permissions.
        </p>
      </div>

      <div className="prose-grit">
        <div className="not-prose mb-8 rounded-xl border border-border/60 bg-muted/20 p-5">
          <p className="text-sm text-muted-foreground">
            <strong className="text-foreground">Three things share a name.</strong> This page is
            about your <em>running application</em>, built in since v3.606.0. The{' '}
            <Link href="/docs/ai-workflows/mcp" className="text-accent hover:underline">
              CLI MCP server
            </Link>{' '}
            is a different thing: it answers questions about your project&apos;s code while you
            build. The{' '}
            <Link href="/docs/plugins/mcp" className="text-accent hover:underline">
              MCP plugin
            </Link>{' '}
            did what this page describes before the scaffold did, and is now refused on any
            project that has the built-in server.
          </p>
        </div>

        <h2>Switching it on</h2>
        <p>
          Four lines in <code>.env</code>, and only the first is needed to let an agent read.
        </p>

        <CodeBlock
          language="bash"
          filename=".env"
          code={`MCP_ENABLED=true
# Let a tool change something. Off by default, deliberately.
MCP_WRITE_ENABLED=false
# Said to every agent once, on connect. Where you tell it what this system is
# for and how your team uses it.
MCP_INSTRUCTIONS="Northwind runs our wholesale orders. A customer is a company, never a person."

# The Ask panel in the admin, for the people who work here.
ASSISTANT_ENABLED=true
ASSISTANT_WRITES=false`}
        />

        <p>
          The assistant also needs a model, which is the same{' '}
          <code>AI_GATEWAY_API_KEY</code> the rest of the AI battery uses. With no key it stays
          off and the panel does not draw itself.
        </p>

        <p>
          <code>AI_PROVIDER</code> chooses the gateway: <code>vercel</code>,{' '}
          <code>openrouter</code> or <code>cloudflare</code>. All three speak the OpenAI
          chat-completions dialect, so the tools, the loop and the code are identical; what
          differs is the address, what the key is, and how model ids are spelled. Cloudflare also
          needs <code>AI_CLOUDFLARE_ACCOUNT_ID</code>, because its account id is part of the URL
          rather than a header, and the API says so at boot instead of calling an address with a
          hole in it.
        </p>

        <p>
          <strong>System → AI and agents</strong> shows which model is configured and has a{' '}
          <strong>Test it</strong> button. Worth using before anybody asks a question: every AI
          failure in a new project is configuration, and a refused key, a model the provider has
          never heard of and a network that never connected all look the same from the outside.
          The check tells them apart in one click.
        </p>

        <p>
          The two write switches are separate on purpose. Letting your own team ask a question is
          one decision, letting an outside agent connect is another, and letting either of them
          change a row is a third. One switch would have made all three the same decision.
        </p>

        <h2>The tools are your routes</h2>
        <p>
          Every resource you generate registers itself. <code>grit generate resource Invoice</code>{' '}
          writes a routes file whose <code>init()</code> calls{' '}
          <code>mcp.RegisterResource</code>, so the tools appear with the resource and leave with
          it. There is no list to maintain and nothing to remove by hand.
        </p>

        <p>Each resource gets these, where the router serves them:</p>

        <CodeBlock
          language="text"
          code={`list_invoices       GET    /api/v1/invoices        page, page_size, search, sort
get_invoice         GET    /api/v1/invoices/:id
describe_invoices   -      the fields, their types and which are required
count_invoices      GET    /api/v1/invoices        how many, over time and by value
create_invoice      POST   /api/v1/invoices        (write)
update_invoice      PUT    /api/v1/invoices/:id    (write)
delete_invoice      DELETE /api/v1/invoices/:id    (write)

create_many_invoices     POST /api/v1/invoices/bulk-create (write) any number of rows
update_many_invoices     POST /api/v1/invoices/bulk-edit   (write) a patch per row
change_many_invoices     POST /api/v1/invoices/bulk        (write) one patch, many ids
change_matching_invoices POST /api/v1/invoices/bulk        (write) one patch, a condition
delete_many_invoices     POST /api/v1/invoices/bulk        (write)
archive_many_invoices    POST /api/v1/invoices/bulk        (write)
restore_many_invoices    POST /api/v1/invoices/bulk        (write) unarchives`}
        />

        <p>
          A tool is offered only when the router actually serves its route, which is asked of
          gin&apos;s own table rather than declared anywhere. So a read-only resource offers
          reads, a resource without the grid endpoints offers no grid tools, and a tool that
          would answer 404 to every call is not in the list at all.
        </p>

        <p>
          <code>count_</code> is the one worth knowing about: it answers &ldquo;how many, per
          month, by status&rdquo; with counts computed in the database, rather than by paging
          through rows. The bulk tools are one request per 500 rows, each its own transaction
          and its own audit entry, which is why they are better than the same tool called in a
          loop. The 500 is the route&apos;s cap, not the tool&apos;s: send 1,452 rows and the
          tool splits them into three requests and reports what landed.
        </p>

        <p>
          A tool call is an HTTP request your API makes to itself. It is built with the caller&apos;s
          own headers and run through the gin engine, so authentication, roles, policies, tenancy,
          record scopes, validation, rate limits and the audit log all apply, unchanged and
          checked again. None of those rules is restated in the MCP package, because there is no
          second path that could drift from the first.
        </p>

        <p>
          That is also why a refusal reads correctly. A tool that is not allowed answers{' '}
          <code>FORBIDDEN</code> from the same middleware that would have refused a browser, and
          the model is handed the error unchanged, because an API saying which field was invalid
          is telling it exactly what to do differently.
        </p>

        <h2>Changing the rows you can describe but not list</h2>

        <p>
          &ldquo;Put every contact whose phone starts with 254 into the Kenyan Friends
          group&rdquo; is a sentence a person says and the server can answer. It was, for a
          while, a sentence no tool took. <code>change_many_</code> wants ids, the table holds
          1,452 rows, and a model can see a page of a hundred at a time, so the selection it
          needs is one it can describe and never enumerate. Asked to do it, an assistant
          listed seven pages, called <code>change_many_contacts</code> with no ids, was
          refused, and reported work that had not happened.
        </p>

        <p>
          <code>change_matching_&lt;resource&gt;</code> takes the description instead:
        </p>

        <CodeBlock
          language="text"
          code={`change_matching_contacts({
  where: "phone starts with +254",
  patch: { group_id: "01a25f7e-792c-7596-8d2d-414a5e034c06" }
})

-> { "matched": 484, "changed": 484, "batches": 1, "scanned": 1452, "in_table": 1452 }`}
        />

        <p>
          The server resolves the condition against the same list route the caller can already
          read, collects every id before it writes anything, then writes through the resource&apos;s
          own bulk route in batches of 500. Reading first and writing second is not an
          implementation detail: a patch that changes whether a row still matches would
          otherwise move rows out from under the paging, and the rows that slid past would
          never be written, under a report of clean success.
        </p>

        <p>
          Because both halves are the resource&apos;s own routes, the permissions, the
          organisation scope and the policy rules apply without this tool knowing they exist.
          A condition that selects rows the caller may not change is refused the same way one
          id would be.
        </p>

        <p>
          <code>preview: true</code> resolves the condition, reports how many records it
          selects and the first few ids, and writes nothing. Worth a call whenever the
          condition is a guess rather than a quotation.
        </p>

        <h3>The condition</h3>

        <p>
          One field, one test, one value. The same grammar <code>read_file</code> takes over a
          spreadsheet, so a condition written against an attached file reads the same written
          against the table it is going into.
        </p>

        <CodeBlock
          language="text"
          code={`<field> <test> <value>

is empty              group_id is empty
is not empty          email is not empty
is                    status is pending
is not                status is not paid
contains              email contains @gmail.com
does not contain      name does not contain test
starts with           phone starts with +254
does not start with   phone does not start with +254`}
        />

        <p>
          A dotted path reaches into a relation the API includes, so{' '}
          <code>group.name is Kenyan Friends</code> works on a record whose group came back as
          an object. A field the resource does not have is refused with the list of the ones it
          does, rather than quietly matching nothing. Case is ignored throughout: a condition
          typed by a model against data typed by a person is never going to agree on it.
        </p>

        <p>
          <code>search</code> and <code>filters</code> narrow what is read before the condition
          is applied, and on a large table they are the difference between reading the rows
          that could match and reading all of them. A scan stops after 10,000 records and says
          so in the same answer as the count, because the failure worth engineering against is
          a model reading a truncated total as &ldquo;all of them&rdquo;.
        </p>

        <h2>Connecting an agent</h2>
        <p>
          In the admin: <strong>System → AI and agents</strong>. Name the agent, tick what it may
          reach, and it issues a key, once.
        </p>

        <p>
          A grant is an endpoint, not a tool, because that is what a key can actually hold: the
          key carries an allowlist of routes, and the tools that call those routes are the tools
          it has. Ticking &ldquo;read invoices&rdquo; grants{' '}
          <code>GET /api/v1/invoices</code>, which is <code>list_invoices</code>,{' '}
          <code>get_invoice</code> and <code>describe_invoices</code>: one grant, three tools, and
          no way to hold one without the others.
        </p>

        <p>
          The key acts as the person who made it. It can never reach more than they can, and
          revoking it is revoking one key rather than rotating a shared secret.
        </p>

        <CodeBlock
          language="json"
          filename=".mcp.json"
          code={`{
  "mcpServers": {
    "northwind": {
      "url": "https://api.example.com/api/v1/mcp",
      "headers": { "Authorization": "Bearer grit_sk_..." }
    }
  }
}`}
        />

        <p>
          The screen shows this JSON filled in with the real address and the key, and it adds{' '}
          <code>POST /api/v1/mcp</code> to the allowlist for you: a key that may read invoices but
          may not reach the endpoint it has to speak through is a key that fails on connect with
          nothing to show for it.
        </p>

        <h2>Ask, in the admin</h2>
        <p>
          With <code>ASSISTANT_ENABLED</code> set, the top bar grows an <strong>Ask</strong>{' '}
          button. Somebody types a question in their own words, the model calls the same tools,
          and the answer comes back with the tool output beside it.
        </p>

        <p>
          The panel draws that output rather than trusting the sentence to describe it: an array
          becomes a table, a single record becomes a field list, and the row count says what is on
          screen against what exists. So the figures somebody reads are the API&apos;s, not the
          model&apos;s, and when the two disagree both are visible.
        </p>

        <p>
          It renders from the envelope rather than from the tool name, which is what keeps it one
          component. A resource generated next month shows up correctly without anybody editing
          the panel.
        </p>

        <p>Three rules do most of the work:</p>

        <ul>
          <li>
            The model may not state a figure, name, date or status it did not get from a tool in
            that conversation. A model asked how many orders are overdue will produce a number
            whether or not it knows one, and a plausible wrong number in a business tool is worse
            than a refusal, because nobody checks it.
          </li>
          <li>
            The loop stops after twenty steps (<code>ASSISTANT_MAX_STEPS</code>), and an answer
            cut short says so instead of passing itself off as whole. Six was the first number
            and it was too few: &ldquo;create twenty contacts from this list&rdquo; is a describe,
            then the writes, then a count.
          </li>
          <li>
            The panel counts refusals itself rather than believing the sentence. Asked to create
            ten records against an endpoint that answered 404 ten times, a model will tell you it
            created ten records; the count beside it says ten actions were refused.
          </li>
          <li>
            Tools run as the person asking. A smaller number than they expected is usually a
            permission rather than missing data, and the model is told to say so.
          </li>
        </ul>

        <h2>The assistant page, and conversations that are kept</h2>
        <p>
          The panel answers one question. <strong>System &rarr; AI and agents &rarr; Assistant</strong>{' '}
          is where a conversation lives: a rail of past conversations grouped by
          when you had them, the exchange in the middle, and a composer that
          keeps its attachments. Open an old one and it comes back whole,
          including every tool the assistant ran. Rename one in place, delete
          one, start another.
        </p>
        <p>
          The panel writes to the same store, so a question asked there is
          waiting on the page, with an <strong>Open in Assistant</strong> link to
          carry on. Two tables, <code>chat_sessions</code> and{' '}
          <code>chat_messages</code>, scoped to the person who asked and to
          their organization: nobody reads anybody else&apos;s.
        </p>
        <p>
          What a rejoined conversation tells the model is the text of each turn
          and the files attached to it, not the tool calls in between.
          Replaying those would multiply the tokens on every turn, and the
          answer already says what they did. The files matter: attach a CSV on
          one turn and ask for the rows to be imported on the next, and the
          second turn can still see the file.
        </p>

        <h2>A file you attach is kept, and imported whole</h2>
        <p>
          An attachment is uploaded rather than pasted. It goes to{' '}
          <code>POST /api/v1/ai/chat-files</code>, is stored in{' '}
          <code>chat_attachments</code> against the person who attached it and
          their organization, and comes back as a download link on the turn it
          belongs to, in that conversation, for as long as the conversation
          exists. Deleting the conversation deletes the files with it. Text
          formats only, up to 8&nbsp;MB: CSV, spreadsheets, JSON, Markdown,
          plain text. An <code>.xlsx</code> is converted to CSV in the browser
          first, because the sheet is the data and the workbook is not.
        </p>
        <p>
          What the model is shown is a <strong>sample</strong>: the column names,
          the true row count, and the first twelve rows. That is deliberate.
          Seventeen hundred rows in a prompt is most of a context window spent
          on data the model is only going to copy back out, and the copy is
          where it invents a phone number.
        </p>
        <p>
          So the rows never go near it. The model gets one tool,{' '}
          <code>import_rows</code>, and the only thing it is asked to work out
          is the <strong>mapping</strong>: which of the file&apos;s columns feed
          which of the table&apos;s. A Google Contacts export is 39 columns
          called things like <code>E-mail 1 - Value</code>, and a contacts table
          has three. Working that out is what a model is good at.
        </p>
        <pre><code>{`import_rows({
  file_id:  "01a25b95-082f-7209-bf2b-240616cea073",
  resource: "contacts",
  mapping:  {
    "name":  "First Name + Last Name",
    "email": "E-mail 1 - Value",
    "phone": "Phone 1 - Value",
  },
})`}</code></pre>
        <p>
          Two source columns join with <code>+</code>, and a quoted piece is a
          literal, so <code>&quot;Dr&quot; + Last Name</code> works and an empty
          middle name does not leave two spaces. Column names are matched
          through punctuation and case, so <code>email 1 value</code> finds{' '}
          <code>E-mail 1 - Value</code>. A column the model invented is reported
          back rather than filled with nothing, and a mapping that matches no
          real column is refused with the file&apos;s own column names in the
          message, so the next attempt can be right.
        </p>
        <p>
          The server then streams the whole file through the resource&apos;s own
          CSV import: the same route the import screen posts to, the same
          validation, the same organization scope, the same per-row errors and
          the same background job. <code>import_status</code> reads the
          progress. The tool is offered only for resources that have an import,
          which is every resource <code>grit generate resource</code> makes.
        </p>
        <p>
          A small file skips all of this. Under a dozen rows there is no sample
          to be a sample of, the model sees the whole thing, and it creates the
          records directly, which is both faster and easier to read.
        </p>

        <h3>A column in the wrong format is not a dead end</h3>
        <p>
          The first version of this could only move a column. Asked to import a
          real contacts export into a table that wants international numbers,
          the assistant imported 656 rows, failed 861, and said so plainly:{' '}
          <code>import_rows</code> &ldquo;only copies a column across as it is,
          with no way to reformat it or add a +256 prefix.&rdquo; It was right,
          and the only thing left to offer was to go and edit the spreadsheet.
        </p>
        <p>
          A mapping can transform a value on its way in. Add <code>|</code> and
          a step, as many as you like, applied in order:
        </p>
        <pre><code>{`import_rows({
  file_id:  "01a25b95-082f-7209-bf2b-240616cea073",
  resource: "contacts",
  mapping:  {
    "name":  "First Name + Last Name | title",
    "email": "E-mail 1 - Value | lower",
    "phone": "Phone 1 - Value | phone:+256",
  },
})`}</code></pre>
        <p>
          The steps are <code>trim</code>, <code>lower</code>,{' '}
          <code>upper</code>, <code>title</code>, <code>digits</code>,{' '}
          <code>slug</code>, <code>prefix:text</code>, <code>suffix:text</code>,{' '}
          <code>replace:old=new</code>, <code>default:text</code>,{' '}
          <code>truncate:30</code>, <code>phone:+256</code> and{' '}
          <code>date</code>.
        </p>
        <p>
          <code>phone</code> is the one the rest were written around. It reads{' '}
          <code>0782 531818</code>, <code>(070) 227-0589</code>,{' '}
          <code>00256772123456</code> and <code>(+25471)3411817</code> and
          writes each as the number it is, leaving a number that already
          carries its own country code where it is rather than moving it to
          yours. <code>date</code> takes the file&apos;s spelling as an
          argument, <code>date:DD/MM/YYYY</code>, because 03/04/2026 is two
          different days and nothing in the value settles which. With no
          argument it accepts only the spellings that cannot be read two ways.
        </p>
        <p>
          A transform never fails. A value it cannot make sense of is left
          alone, so the import&apos;s own validation rejects that row with a
          message about the value rather than one about the mapping.
        </p>

        <h3>Reading the file, not the sample</h3>
        <p>
          The same answer carried a second complaint: &ldquo;I also can&apos;t
          read the full file, only the 12-row sample.&rdquo; Two tools fix that
          without putting the file in the prompt.
        </p>
        <p>
          <code>read_file</code> reads rows of the real file, up to 200 a call,
          narrowed by one condition: <code>Phone 1 - Value is empty</code>,{' '}
          <code>E-mail 1 - Value contains @gmail.com</code>. The tests are{' '}
          <code>is empty</code>, <code>is not empty</code>, <code>is</code>,{' '}
          <code>is not</code>, <code>contains</code> and{' '}
          <code>starts with</code>. Rows come back with their row numbers in
          the file.
        </p>
        <p>
          <code>file_column_report</code> answers the question a window cannot,
          which is what a whole column holds, in one call whatever the size of
          the file: how many rows are filled, how many blank, how many distinct
          values, the commonest ones, and the <strong>shapes</strong> the
          values take with a count for each. A shape is the value with its
          content taken out, digits written as 9 and letters as a, so{' '}
          <code>0782 531818</code> is <code>9999 999999</code> and{' '}
          <code>+256772123456</code> is <code>+999999999999</code>. A phone
          column reported as 861 rows of one and 656 of the other turns
          &ldquo;most of this file is in the wrong format&rdquo; from an
          impression into a number, before anything is imported.
        </p>

        <h3>The second attempt is not the whole file again</h3>
        <p>
          After a partial import, part of the file is in the table and sending
          it again duplicates those rows. <code>import_rows</code> takes{' '}
          <code>rows</code>, written as <code>1-120</code> or <code>340</code>{' '}
          or <code>900-</code>, numbered the way <code>read_file</code> reports
          them, and <code>where</code>, written the same way as{' '}
          <code>read_file</code>&apos;s condition. Either one narrows what is
          sent.
        </p>

        <h2>A knowledge base</h2>
        <p>
          Tables hold the records. Nothing in a table says that a customer is a
          company and never a person, or what your refund policy is after
          fourteen days. <strong>System &rarr; AI and agents &rarr; Knowledge</strong>{' '}
          is where that goes: upload a document or paste the text.
        </p>
        <p>
          PDFs, spreadsheets, CSV, Markdown, JSON and plain text are read in the
          browser, so you see what will be stored before you save it. A scanned
          PDF is pictures of words, and the screen says so rather than saving a
          document the assistant would read as blank. Saved text is split into
          overlapping passages and searched by keyword, and the same screen has
          a <strong>Try a question</strong> box that runs the identical search
          the assistant runs: if a question does not find the passage there, it
          will not find it in an answer either.
        </p>
        <p>
          Connected agents get <code>search_knowledge</code> and{' '}
          <code>list_knowledge</code>. Reading is open to anyone signed in;
          adding and removing is admin only, because what an agent reads as fact
          about your business is not something every account should be able to
          edit.
        </p>

        <h2>What it all did</h2>
        <p>
          <strong>System → AI analytics</strong> counts what the assistant and your agents
          actually did: questions asked, how many tool calls worked, what a typical answer takes,
          tokens, which tools get used and who is asking. Every figure comes from rows the
          application wrote as the work happened, not from the model&apos;s account of itself.
        </p>
        <p>
          Cost appears only where the gateway reports one. OpenRouter returns a cost per call and
          it is summed; the others do not, and a figure worked out from a rate card would be a
          number somebody puts in a budget and nobody can check. Where there is none, the tile
          shows tokens and says so.
        </p>

        <h2>Who can see what</h2>
        <p>
          Nothing here is a new permission system. An agent reaches what its key&apos;s owner
          reaches, narrowed by the grants that were ticked. A person using Ask reaches exactly
          what they reach in the admin. A resource generated with{' '}
          <Link href="/docs/security/row-rules" className="text-accent hover:underline">
            <code>--confidential</code>
          </Link>{' '}
          stays confidential, because the refusal comes from the same middleware either way.
        </p>

        <h2>Bringing a file into the conversation</h2>
        <p>
          The composer takes an <code>.xlsx</code>, <code>.csv</code> or text file. It is read in
          the browser by the same reader the import screen uses, so nothing is uploaded and
          nothing is stored: the question carries what the file says, and you can see what was
          read before you send it. A spreadsheet arrives as rows with its header, up to the first
          fifty, and the model is told how many rows the file actually has so that it asks about
          the rest rather than quietly reporting fifty.
        </p>
        <p>
          The microphone dictates, where the browser has the Web Speech API: Chrome and Edge
          today. It is absent elsewhere rather than present and dead.
        </p>
        <p>
          For a few hundred rows, ask the assistant. For a real import, the resource&apos;s own
          import screen is better: it maps columns, validates every row before writing any of
          them, and runs in the background.
        </p>

        <h2>What is not here yet</h2>
        <p>
          Charts. The tools today are the CRUD routes and your resources&apos;
          own; an aggregation tool is what charts need first, and it is the next
          piece.
        </p>
      </div>

      <div className="mt-16 flex items-center justify-between border-t border-border/50 pt-8">
        <Link href="/docs/ai-workflows/mcp">
          <Button variant="ghost" className="gap-2">
            <ArrowLeft className="h-4 w-4" />
            MCP Server (CLI)
          </Button>
        </Link>
        <Link href="/docs/ai-workflows/llms-txt">
          <Button variant="ghost" className="gap-2">
            llms.txt
            <ArrowRight className="h-4 w-4" />
          </Button>
        </Link>
      </div>
    </DocsShell>
  )
}
