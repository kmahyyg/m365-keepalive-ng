# Configuring Your First App Registration on Microsoft Entra ID

This guide walks you through creating an Azure AD (Microsoft Entra ID) app registration that m365keepalive uses to call the Microsoft Graph API via the Client Credentials flow.

## Prerequisites

- A Microsoft 365 Developer Subscription (or any M365 tenant where you have admin access)
- Global Administrator or Application Administrator role on the tenant

## Step 1: Create the App Registration

1. Sign in to the [Microsoft Entra admin center](https://entra.microsoft.com)
2. Navigate to **Identity** > **Applications** > **App registrations**
3. Click **New registration**
4. Fill in:
   - **Name**: `m365keepalive` (or any name you prefer)
   - **Supported account types**: Select **Accounts in this organizational directory only** (Single tenant)
   - **Redirect URI**: Leave blank (not needed for Client Credentials flow)
5. Click **Register**

After creation, note down the following from the **Overview** page:
- **Application (client) ID** — this is your `client_id`
- **Directory (tenant) ID** — this is your `tenant_id`

## Step 2: Create a Client Secret

1. In your app registration, go to **Certificates & secrets**
2. Click **New client secret**
3. Set a description (e.g., `m365keepalive`) and choose an expiry period
   - Recommended: 24 months (you will need to rotate before expiry)
4. Click **Add**
5. **Copy the secret Value immediately** — it is only shown once. This is your `client_secret`

## Step 3: Grant API Permissions

This application uses **Application permissions** (not Delegated), since it runs without a signed-in user.

1. Go to **API permissions** > **Add a permission** > **Microsoft Graph** > **Application permissions**
2. Add the following permissions:

| Permission | Used by |
|---|---|
| `User.Read.All` | `user_get`, `users_list` |
| `Mail.Read` | `mail_list`, `mail_folders` |
| `Mail.Send` | `mail_send_self` |
| `Calendars.Read` | `calendar_events` |
| `Contacts.Read` | `contacts_list` |
| `Directory.Read.All` | `directory_roles` |
| `Files.Read.All` | `onedrive_root` |
| `Files.ReadWrite.All` | `file_upload_delete` |
| `MailboxSettings.Read` | `mailbox_settings` |
| `Sites.Read.All` | `sites_list` |
| `Group.Read.All` | `groups_list` |
| `People.Read.All` | `people_list` |
| `Presence.Read.All` | `presence_get` |
| `Tasks.ReadWrite.All` | `todo_create_delete` |
| `Team.ReadBasic.All` | `teams_list` |

You do not need to add all of them. Only add permissions for the Graph API endpoints you plan to schedule. At minimum, add `User.Read.All` so the connectivity test works.

Do not add `Notes.Read.All` for this tool. Microsoft no longer supports app-only tokens for OneNote Graph APIs as of March 31, 2025, and this tool uses the Client Credentials app-only flow.

> **WARNING:** Some tasks perform write operations (marked as "complex" in the catalog):
> - `mail_send_self` sends an email to the configured user's mailbox
> - `file_upload_delete` uploads a temporary file to OneDrive then deletes it
> - `todo_create_delete` creates a To Do list and task then deletes both
>
> **Use a separate, dedicated Azure AD account** for this application to avoid any risk of data loss or interference with production mailboxes and files.

3. After adding permissions, click **Grant admin consent for [your tenant]**
4. Confirm the prompt. All permissions should show a green checkmark under "Status"

> Without admin consent, the Client Credentials token will not carry the required scopes and Graph API calls will return 403.

## Step 4: Find Your User ID

The tool needs a `user_id` to call per-user Graph endpoints (mail, calendar, OneDrive). This should be the **UPN** (e.g., `admin@yourtenant.onmicrosoft.com`) or the **Object ID** (UUID) of the target user.

To find it:
- In the Entra admin center, go to **Identity** > **Users** > **All users**
- Click the target user
- Copy either the **User principal name** or the **Object ID**

## Step 5: Configure in m365keepalive

1. Start the application and complete the initial password setup
2. Navigate to the **Apps** page
3. Click **Add App** and fill in:
   - **Name**: A friendly label (e.g., `My Dev Tenant`)
   - **Tenant ID**: The Directory (tenant) ID from Step 1
   - **Client ID**: The Application (client) ID from Step 1
   - **Client Secret**: The secret value from Step 2
   - **User ID**: The UPN or Object ID from Step 4
4. Click **Save**, then click **Test** to verify connectivity

If the test succeeds, you can proceed to the **Tasks** page to schedule Graph API calls.

## Troubleshooting

### Test returns "authentication failed"

- Double-check tenant ID, client ID, and client secret for typos
- Ensure the client secret has not expired
- Verify the app registration is in the correct tenant

### Test returns 403 Forbidden

- Admin consent has not been granted. Go back to **API permissions** and click **Grant admin consent**
- The permission you need may not be added yet

### Test returns 404 Not Found

- The user_id is incorrect. Verify the UPN or Object ID exists in your tenant

### Token error "invalid_client"

- The client secret may have been copied incorrectly (watch for trailing spaces)
- The app registration may have been deleted or disabled

## Security Notes

- The client secret grants full access to the consented permissions across your tenant. Store it securely.
- m365keepalive stores the secret in a local SQLite database at `~/.m365keepalive/data.db`. Protect this file with appropriate filesystem permissions.
- Rotate the client secret before it expires. After rotation, update the secret in the Apps page.
- Use the principle of least privilege: only grant permissions for the endpoints you actually intend to schedule.
