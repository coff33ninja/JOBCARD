# JobCard support, diagnostics and safe data export

## What to collect first

For a normal support request, start with non-business diagnostics:

1. JobCard executable version/build and Windows version.
2. The relevant time window and the screen/action that failed.
3. A copy of the local application log at %APPDATA%\JobCardLauncher\jobcard.log.
4. The output of the executable's --check-integrity command, if database health is relevant.
5. A screenshot with customer names, contact details, invoice/payment references and signatures obscured.

Current backend logs use event/key-value records. Internal failures record a safe event name and Go error type rather than raw OS/SQLite errors, and routine logs do not include client/data/template paths. The log file is opened with restrictive permissions. Do not add customer content, tokens or secrets to a support message.

## Create and verify a complete backup

A JobCard backup contains the SQLite database and configured Data, Clients and Templates roots, including private attachments. Treat the resulting archive as confidential business data. It is not encrypted by the backup command and must not be sent through ordinary email or public file-sharing links.

From PowerShell, using the same executable and the configured paths:

    .\jobcard.exe --backup C:\Backups\JobCard-support.zip

If using explicit paths:

    .\jobcard.exe --backup C:\Backups\JobCard-support.zip --data-dir "D:\JobCard\Data" --clients-dir "D:\JobCard\Clients" --templates-dir "D:\JobCard\Templates"

Verify before relying on or transferring the archive:

    .\jobcard.exe --verify-backup C:\Backups\JobCard-support.zip

A successful verification checks the archive manifest, file hashes and SQLite integrity. Keep at least one verified backup separate from the machine being upgraded.

## Restore safely

Restore only to a new, unused destination. Never point restore at the current data directory:

    .\jobcard.exe --restore C:\Backups\JobCard-support.zip --restore-to D:\JobCard-Restore-Test

The command creates separate data, clients and templates folders under the destination and verifies the restored archive. Start the restored copy with explicit --data-dir, --clients-dir and --templates-dir overrides on a different loopback port before considering a cutover.

After restoring, run:

    .\jobcard.exe --check-integrity --data-dir "D:\JobCard-Restore-Test\data" --clients-dir "D:\JobCard-Restore-Test\clients" --templates-dir "D:\JobCard-Restore-Test\templates"

Do not overwrite or merge an existing destination. Preserve the original backup and source profile until the restored copy has been independently checked.

## Data exports sent to customers

- DOCX/PDF invoice, quotation and job-card exports contain customer and business information. Review recipient, line items, totals, tax, payment status, bank details and branding before sending.
- The register spreadsheet is a business-wide export and may include many customers. Share only the rows or fields the recipient is authorized to receive.
- Exported documents are copied into the configured client folder. Check the destination and file contents before attaching them to email or a messaging service.
- Never send the SQLite database, full client-files folder, private attachments directory, raw backup archive or unredacted logs as a routine support attachment.

## Secure transfer and redaction

If support genuinely requires a backup, agree on a secure transfer method first. Restrict access to the named recipient, use encryption in transit and at rest where available, and delete temporary copies after the issue is resolved. Redact client names, phone numbers, email addresses, physical addresses, payment references, bank information, signatures, access tokens, session URLs and any unrelated records from screenshots or excerpts.

## Cloudflare/browser access

The KUSANAGI public browser URL is protected by Cloudflare Access. An anonymous HTTP 302 redirect to the Access login is expected. Do not disable Access, expose the local port, or change the Cloudflare Tunnel as a troubleshooting shortcut. Follow docs/deployment/cloudflare-access-kusanagi.md.
