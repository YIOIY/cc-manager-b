// In-app help (en-US): operator manual and FAQ. Keep labels in sync with the UI.
// Do not put server addresses, tokens, or passwords in this file.

import type { HelpAreaKey, HelpGroupKey, HelpTopic } from './types'

export const helpGroups: { key: HelpGroupKey; label: string }[] = [
  { key: 'manual', label: 'Operator manual' },
  { key: 'faq', label: 'FAQ' },
]

export const helpAreas: { key: HelpAreaKey; label: string }[] = [
  { key: 'onboard', label: 'Onboarding' },
  { key: 'connection', label: 'Platform connections' },
  { key: 'money', label: 'Usage & dashboard' },
  { key: 'account', label: 'Account & sign-in' },
]

/** The onboarding route on the help home: each stage opens the topic that covers it. */
export const helpPath: { title: string; text: string; topic: string }[] = [
  { title: 'Prepare', text: 'Platform connection, proxy, account details', topic: 'prepare' },
  { title: 'Connect account', text: 'Choose platform and proxy, authorize with Claude', topic: 'onboard' },
  { title: 'Complete details', text: 'Password, subscription dates, device ID', topic: 'faq-missing-fields' },
  { title: 'Confirm submission', text: 'Review, then submit to the platform', topic: 'onboard' },
  { title: 'Review outcome', text: 'Status meanings, failure reasons, and retry', topic: 'after-submit' },
]

/** Words people most often come here with. */
export const helpSuggestions = ['Device ID', '403', 'Copy', 'USD amounts', 'Outcome pending']

export const helpTopics: HelpTopic[] = [
  {
    id: 'prepare',
    group: 'manual',
    title: 'Before you onboard',
    summary: 'You need an active platform connection, a proxy, and the account details.',
    icon: 'checklist',
    keywords: ['prepare', 'prerequisites', 'requirements'],
    blocks: [
      {
        type: 'p',
        text: 'Onboarding submits a Claude account’s details and credentials to your supplier platform. Confirm all three items below before you start.',
      },
      {
        type: 'list',
        items: [
          'Platform connection: In 「Platform settings」, you have a connection whose status is 「Enabled」 and whose TOKEN shows 「Configured」. If it is missing or disabled, it will not appear under 「Submit to」 in the onboarding dialog.',
          'Proxy: In the 「Proxy pool」, there is an available proxy that is not already bound to another account. The create dialog only lists unassigned proxies; authorization and onboarding both run through the proxy you choose.',
          'Account details: Account email, delivery password, plan, registration date, plan start and end dates, and the device ID for that account.',
          'Onboarding quotas: Admins can cap daily onboarding site-wide and allowed time windows in 「System settings」; 「Users & permissions」 can set a per-user daily cap (0 = no limit).',
        ],
      },
      {
        type: 'note',
        tone: 'info',
        text: 'Platform connections and user permissions are maintained by admins. If you do not see a menu or button, your account lacks the required permission—contact an admin.',
      },
      { type: 'link', text: 'Next: Create and onboard', topic: 'onboard' },
    ],
  },
  {
    id: 'onboard',
    group: 'manual',
    title: 'Create and onboard (three steps)',
    summary: 'From 「New account」, submit an account to the platform in three steps.',
    icon: 'onboard',
    keywords: ['onboard', 'new account', 'add account', 'authorize', 'OAuth', 'workflow'],
    blocks: [
      {
        type: 'p',
        text: 'Entry point: 「New account」 in the top right of 「Account management」. The dialog has three steps: Connect account, Complete details, Confirm submission.',
      },
      {
        type: 'flow',
        steps: [
          { title: 'Connect account', text: 'Choose platform and proxy, sign in to Claude and authorize' },
          { title: 'Complete details', text: 'Password, plan dates, device info' },
          { title: 'Confirm submission', text: 'Review and submit to the platform' },
        ],
      },
      {
        type: 'steps',
        items: [
          'Connect account: Under 「Submit to」, pick a platform connection. Under 「Authorization & onboarding proxy」, pick a proxy (only proxies not bound to other accounts are listed), then click 「Sign in to Claude」 to generate an authorization link.',
          'Open the link (click 「Open authorization page」, or copy it into a browser where that Claude account is already signed in), sign in, and approve access. Paste the authorization code, code#state, or full URL from the authorization page into 「Authorization result」, then click 「Confirm authorization result」. On success the panel collapses to 「Account connected」.',
          'Complete details: Authorization brings back email, plan, and registration date (marked 「Fetched automatically」). You still enter the delivery password and plan start/end dates manually; device info is optional—if left blank, a UUID is generated on submit. The 「N items remaining」 checklist lists missing required fields; click 「Go fill」 to jump to each one.',
          'Confirm submission: When everything looks right, click 「Confirm and onboard」. After submit, the card shows 「Submitting」; the result updates automatically to 「Onboarded」 or 「Onboarding failed」.',
        ],
      },
      {
        type: 'note',
        tone: 'info',
        text: 'Authorization links are valid for 30 minutes. Reopening keeps the same link; only 「Void and fetch again」 replaces it. While authorization is in progress, other writes to the account are paused until you finish step three or exit explicitly.',
      },
      {
        type: 'note',
        tone: 'warn',
        text: 'Do not submit the same account twice. If the card shows 「Outcome pending」, check with the platform whether the last attempt was accepted before trying again.',
      },
      { type: 'link', text: 'How to fill device info: Get device ID', topic: 'device-id' },
      { type: 'link', text: 'After submit: Onboarding results and retry', topic: 'after-submit' },
    ],
  },
  {
    id: 'device-id',
    group: 'manual',
    title: 'Get device ID',
    summary: 'Device ID is optional; when you have a real ID, use these steps to collect and enter it.',
    icon: 'device',
    keywords: ['device ID', 'device info', 'claude_device_ids', 'userID', 'device'],
    blocks: [
      {
        type: 'p',
        text: 'Device ID is optional and is not returned by authorization. You can enter a real device ID when you have one; otherwise a UUID is generated on submit. A real ID comes from the computer where that account actually runs Claude Code. On first run, Claude Code stores a 64-character ID in ~/.claude.json under the field userID.',
      },
      {
        type: 'p',
        text: 'When you re-authorize the same account, saved device ID and proxy are kept by default. To change devices, go back from the confirm step with 「Previous」.',
      },
      {
        type: 'p',
        text: 'On that computer, run one of the commands below and paste the full line into 「Device info」.',
      },
      {
        type: 'code',
        label: 'macOS / Linux (Terminal)',
        text: `python3 -c "import json,os;print(json.load(open(os.path.expanduser('~/.claude.json')))['userID'])"`,
      },
      {
        type: 'code',
        label: 'Windows (PowerShell)',
        text: '(Get-Content "$env:USERPROFILE\\.claude.json" | ConvertFrom-Json).userID',
      },
      {
        type: 'list',
        items: [
          'If you have multiple device IDs, separate them with commas or new lines.',
          'If you have the full credential JSON for the account, click 「Import device info from credentials」 and paste it—the system only extracts claude_device_ids and does not replace account credentials.',
          'Device IDs belong to the machine, not the account: enter the ID from the device where this account actually signs in.',
        ],
      },
      {
        type: 'note',
        tone: 'info',
        text: 'The supplier does not document device ID format in their materials. If the platform rejects submission because of this field, send the platform’s message to an admin so they can confirm with the supplier.',
      },
    ],
  },
  {
    id: 'copilot-onboard',
    group: 'manual',
    title: 'Copilot onboarding guide',
    summary: 'Proxy device OAuth or manual auth.json, script & error guide.',
    icon: 'onboard',
    keywords: [
      'Copilot',
      'GitHub',
      'copilot_auth.py',
      'github_oauth',
      'expected_login',
      'expected_plan',
      'device flow',
    ],
    blocks: [
      {
        type: 'p',
        text: 'Select vendor 「Copilot」 in 「Add account」. Enter the GitHub username (not email or display name; e.g. demo-hash for github.com/demo-hash) and account password.',
      },
      {
        type: 'steps',
        items: [
          'One-click proxy authorization: choose a pool proxy first (required for all regions including US), enter the GitHub username, click 「Get device code」, open https://github.com/login/device to enter the user_code, and wait for automatic verification.',
          'Manual auth.json upload/paste: run copilot_auth.py with Python 3.9+ locally to export auth.json and upload or paste it. For US accounts using manual auth.json, proxy may be omitted (platform auto-assigns a US proxy); non-US accounts must supply a proxy.',
          'Fill password, plan (copilot/individual_max or copilot/business), registration date, and plan dates before submitting.',
        ],
      },
      {
        type: 'code',
        label: 'Run copilot_auth.py locally (Python 3.9+)',
        text: 'python3 copilot_auth.py demo-hash',
      },
      {
        type: 'code',
        label: 'auth.json example (4 required fields, no proxy_url)',
        text: `{
  "type": "github_oauth",
  "oauth_token": "ghu_EXAMPLE",
  "expected_login": "demo-hash",
  "expected_plan": "individual_max"
}`,
      },
      {
        type: 'note',
        tone: 'warn',
        text: 'If expected_plan is free, verify the signed-in GitHub account and wait for the subscription or org seat to activate—do not edit the plan value manually. Proxy is selected separately and never written into auth.json.',
      },
      {
        type: 'table',
        head: ['Status', 'Symptom / error', 'Action'],
        rows: [
          ['Pending login', 'No error yet', 'Queue backlog on platform; refresh later without resubmitting.'],
          [
            'Login failed',
            'token exchange failed (403/404)',
            'Check expected_login and subscription/seat, then re-authorize.',
          ],
          [
            'Login failed',
            'invalid account proxy URL',
            'Provide scheme, host, and port; remove path/query on SOCKS URLs.',
          ],
          ['Bind failed', 'no_available_proxy', 'Attach a proxy for non-US, or attach a custom proxy for US.'],
          [
            'Offline',
            'GitHub authorization expired',
            'Re-authorize (or rerun script in a fresh folder) and update credentials.',
          ],
          [
            'Offline',
            'No available Copilot entitlement',
            'Check personal subscription or confirm Business seat assignment.',
          ],
          ['Offline', 'Accept latest GitHub terms', 'Sign in to GitHub to accept updated terms, then re-authorize.'],
        ],
      },
      { type: 'link', text: 'After submit: Onboarding results and retry', topic: 'after-submit' },
    ],
  },
  {
    id: 'after-submit',
    group: 'manual',
    title: 'Onboarding results and retry',
    summary: 'What the five account card statuses mean, and how to retry after a failure.',
    icon: 'result',
    keywords: ['status', 'failed', 'retry', 'task center', 'pending', 'submitting', 'onboarded'],
    blocks: [
      { type: 'p', text: 'The account card shows the current status in the top right:' },
      {
        type: 'table',
        head: ['Status', 'Meaning', 'What to do'],
        rows: [
          [
            'Pending onboarding',
            'The account is saved locally but not yet submitted to the platform.',
            'Click 「Go onboard」 to continue.',
          ],
          ['Submitting', 'Submission to the platform is in progress.', 'Wait—the result updates automatically.'],
          [
            'Onboarded',
            'The platform accepted the account; the card shows platform status and usage.',
            'No action needed.',
          ],
          [
            'Onboarding failed',
            'This attempt did not succeed; your data is still saved.',
            'Click 「Resolve and retry」, fix the issue, and submit again.',
          ],
          [
            'Outcome pending',
            'The request was sent but no clear success or failure was received.',
            'Verify on the platform first; if the account is not there, delete the local account and enter it again.',
          ],
        ],
      },
      {
        type: 'p',
        text: '「Resolve and retry」 opens the submit dialog: choose 「Onboarding platform」, run 「Pre-submit check」, then click 「Submit onboarding」 when it passes. Each attempt and the platform’s reason are visible in 「Task center」.',
      },
      {
        type: 'link',
        text: 'Common failure: Supplier not authorized for vendor',
        topic: 'faq-supplier-not-authorized',
      },
      { type: 'link', text: 'What 「Outcome pending」 means', topic: 'faq-outcome-unknown' },
    ],
  },
  {
    id: 'platform-profile',
    group: 'manual',
    title: 'Edit account details on the platform',
    summary: 'Change plan, dates, notes, and other fields on the platform and sync them locally.',
    icon: 'edit',
    keywords: ['change plan', 'edit platform profile', 'notes', 'plan dates', 'balance'],
    blocks: [
      {
        type: 'p',
        text: 'Onboarded account cards and details offer 「Edit platform profile」 to update the plan, dates, notes, and other fields on the platform and sync them locally. Administrators can edit other users’ accounts; other users can only edit their own. Permission and a working platform web login are required.',
      },
      {
        type: 'steps',
        items: [
          'Click 「Edit platform profile」. The form shows current platform values. You can change plan, registration date, plan start/end, registration region, balance, payment method, registration device, top-up date, warranty period, and notes. 「Fill from local profile」 copies local plan, dates, and region into the form.',
          'Click 「Next」 and compare 「Current on platform」 with 「New value」 for each changed field only.',
          'Click 「Submit to platform」. This cannot be undone; password, credentials, tags, and proxy are not changed.',
        ],
      },
      {
        type: 'note',
        tone: 'info',
        text: 'The button is hidden when: the account is not onboarded, the platform removed the account, web login is not configured for the connection, or the web channel is suspended.',
      },
      { type: 'link', text: '「Platform profile was just updated—reopen」', topic: 'faq-profile-conflict' },
    ],
  },
  {
    id: 'connections',
    group: 'manual',
    title: 'Platform connections (admin)',
    summary: 'Create, edit, and disable connections; configure web login and USD rate.',
    icon: 'settings',
    keywords: ['platform settings', 'Token', 'web login', 'test login', 'enable', 'disable'],
    blocks: [
      {
        type: 'p',
        text: 'Each connection in 「Platform settings」 maps to one supplier account. Onboarding uses the OpenAPI Token; account status, usage, and per-model billing are read on a schedule via 「Web console login」.',
      },
      {
        type: 'steps',
        items: [
          'Create: Click 「New connection」, then enter name, Base URL, OpenAPI Token, and time zone.',
          'USD rate: Set according to platform billing (default 7.2); update here when the platform changes it.',
          'Edit: Click 「Edit」 on the row. Leaving Token or login password blank keeps the current value—the system does not show existing secrets.',
          'Web login: Enter the supplier console username and password, save, reopen the connection, and click 「Test login」 to verify.',
          'Disable: Turn off 「Enabled」. Disabled connections cannot onboard and stop syncing.',
        ],
      },
      {
        type: 'note',
        tone: 'warn',
        text: 'One connection = one supplier account. When onboarding, confirm 「Submit to」 points at a connection allowed to receive that account type.',
      },
      { type: 'link', text: 'Delete blocked: connection still has accounts', topic: 'faq-connection-in-use' },
      { type: 'link', text: 'Web channel suspended—how to recover', topic: 'faq-web-suspended' },
    ],
  },
  {
    id: 'dashboard',
    group: 'manual',
    title: 'Reading the dashboard',
    summary: 'What each section measures and where the numbers come from.',
    icon: 'dashboard',
    keywords: ['dashboard', 'near limit', 'spend', 'needs attention', 'sync'],
    blocks: [
      { type: 'p', text: 'The dashboard answers one question: do your accounts still have headroom? Top to bottom:' },
      {
        type: 'table',
        head: ['Section', 'What it shows'],
        rows: [
          [
            'Top four metrics',
            'Total platform accounts (active, banned), accounts near limits, today’s spend, 7-day spend. Amounts are in USD; under 7-day spend you see daily average and change vs yesterday.',
          ],
          [
            'Totals',
            'All accounts: lifetime spend, lifetime tokens, average utilization in both windows, accounts expiring within 30 days.',
          ],
          [
            'Needs attention',
            'Near limit, banned or failed, expiring within 30 days, removed on platform, or local vs platform mismatch. Click a row to open the account.',
          ],
          [
            'Spend',
            'Daily spend for the last 7 days (today hatched), hourly spend for the last 24 hours, and breakdown by model and by account.',
          ],
          [
            'Quota board',
            'One row per account: usage in the 5-hour and 7-day windows, reset times, lifetime spend. The 80% line marks “near limit”. Click a row to open the account.',
          ],
          ['Account breakdown', 'Same accounts grouped by platform status, onboarding status, plan, and expiry.'],
          ['Recent onboarding', 'Latest submission results. Requires permission to view 「Task center」.'],
          ['System status', 'Last run and status for web sync and metrics sync, plus proxy and task counts.'],
        ],
      },
      {
        type: 'note',
        tone: 'info',
        text: 'Last-24-hour spend is estimated from usage sync every 10 minutes. It may differ slightly from per-model billing totals.',
      },
      { type: 'link', text: 'Metrics sync shows 「Platform not enabled」', topic: 'faq-metrics-not-enabled' },
      { type: 'link', text: 'Where USD amounts come from', topic: 'faq-usd-amount' },
    ],
  },
  {
    id: 'feedback',
    group: 'manual',
    title: 'Feedback and suggestions',
    summary: 'Report issues or ideas in the app; track status and replies.',
    icon: 'feedback',
    keywords: ['voice of user', 'feedback', 'suggestion', 'bug', 'report'],
    blocks: [
      {
        type: 'p',
        text: 'Errors, stuck workflows, wrong results, or ideas for improvement—submit them here without hunting for someone on chat.',
      },
      {
        type: 'steps',
        items: [
          'Click 「Feedback」 at the top right (available on every page). When an error toast appears, you can click 「Report this issue」 inside it to attach error code and request ID automatically.',
          'Pick a type (problem, feature suggestion, other) and describe what you were doing, what you saw, and what you expected. Title is optional.',
          'Click 「Submit feedback」. Find your item under 「Voice of user」 with status and admin replies.',
        ],
      },
      {
        type: 'table',
        head: ['Status', 'Meaning'],
        rows: [
          ['Open', 'Received; not yet handled.'],
          ['In progress', 'An admin is reviewing; there may already be a reply.'],
          ['Resolved', 'Addressed or accepted; the reply explains what was done.'],
          ['Won’t fix', 'Not planned or not an issue; the reply explains why.'],
        ],
      },
      {
        type: 'note',
        tone: 'info',
        text: 'Feedback includes the current page, browser info, and (when opened from an error) error code and request ID. It does not include form values, search terms, passwords, or credentials.',
      },
      {
        type: 'note',
        tone: 'info',
        text: 'Regular users only see their own feedback. Users with 「Handle user feedback」 see everything and can reply and change status.',
      },
    ],
  },
  {
    id: 'faq-supplier-not-authorized',
    group: 'faq',
    title: 'Onboarding failed: “Supplier not authorized for this vendor”',
    summary: 'This connection is not allowed to receive that account type—switch connection or ask the supplier.',
    area: 'onboard',
    keywords: ['403', 'PLATFORM_AUTH_FAILED', 'authentication', 'not authorized', 'platform rejected'],
    blocks: [
      {
        type: 'p',
        text: 'You see “The platform rejected authentication for this request. Platform message: Supplier is not authorized for this vendor” (HTTP 403).',
      },
      {
        type: 'p',
        text: 'Meaning: the supplier account tied to the connection you used is not authorized to receive this class of account. Password and credentials are fine—re-entering or retrying repeatedly will not help.',
      },
      {
        type: 'steps',
        items: [
          'Click 「Resolve and retry」 and note which connection is selected under 「Onboarding platform」.',
          'If it is wrong, switch to an authorized connection and submit again.',
          'If this is your only connection, contact an admin: the supplier must enable the vendor for that account, or you must use the correct connection.',
        ],
      },
    ],
  },
  {
    id: 'faq-connection-disabled',
    group: 'faq',
    title: 'Platform grayed out under 「Submit to」',
    summary: 'Only enabled connections with a configured Token can be selected.',
    area: 'onboard',
    keywords: ['gray', 'disabled', 'cannot select', 'Submit to', 'token missing'],
    blocks: [
      {
        type: 'p',
        text: 'Only connections with status 「Enabled」 are selectable. Gray means the connection is disabled in 「Platform settings」 or has no Token configured.',
      },
      {
        type: 'p',
        text: 'Ask an admin to open 「Platform settings」, click 「Edit」 on that connection, set the OpenAPI Token, and turn on 「Enabled」.',
      },
      { type: 'link', text: 'Platform connection settings', topic: 'connections' },
    ],
  },
  {
    id: 'faq-copy-link',
    group: 'faq',
    title: '“Could not copy automatically” for authorization link',
    summary: 'Use 「Open authorization page」 or select and copy the link manually.',
    area: 'onboard',
    keywords: ['copy', 'clipboard', 'authorization link', 'open authorization page'],
    blocks: [
      {
        type: 'p',
        text: 'Some browsers or restricted environments block clipboard writes from web pages. When you see this message:',
      },
      {
        type: 'list',
        items: [
          'Click 「Open authorization page」 and complete authorization in the new tab;',
          'Or select all text in the 「Authorization link」 field and copy manually.',
        ],
      },
    ],
  },
  {
    id: 'faq-link-expired',
    group: 'faq',
    title: '“Authorization link expired”',
    summary: 'Links expire after 30 minutes, after use, or when replaced—fetch a new one.',
    area: 'onboard',
    keywords: ['OAUTH_SESSION_EXPIRED', 'expired', 'void and fetch again'],
    blocks: [
      {
        type: 'p',
        text: 'A link expires when: it is older than 30 minutes, you clicked 「Void and fetch again」, submit completed, you voided explicitly, or the system just restarted. Changing the proxy does not remove the old link—you must click 「Void and fetch again」.',
      },
      {
        type: 'p',
        text: 'Click 「Void and fetch again」, authorize with the new link, and paste the new authorization result. Codes from the old link cannot be reused.',
      },
    ],
  },
  {
    id: 'faq-missing-fields',
    group: 'faq',
    title: 'Authorized but still “N items remaining”',
    summary: 'Password and plan dates are not from authorization—you must enter them; device ID is optional.',
    area: 'onboard',
    keywords: ['remaining', 'missing', 'checklist', 'incomplete'],
    blocks: [
      {
        type: 'p',
        text: 'Authorization only returns account email, plan, registration date, and credentials. It does not provide:',
      },
      {
        type: 'list',
        items: [
          'Delivery password (required)',
          'Plan start and end dates (required—use your subscription invoice)',
          'Device info (optional; UUID is generated on submit if empty)',
          'Platform connection and delivery proxy (if not chosen in step one)',
        ],
      },
      {
        type: 'p',
        text: 'Each checklist row has 「Go fill」 to jump to the field; completed items are checked automatically. You can submit only when all required items are done.',
      },
      { type: 'link', text: 'Get device ID', topic: 'device-id' },
    ],
  },
  {
    id: 'faq-outcome-unknown',
    group: 'faq',
    title: 'Account shows 「Outcome pending」',
    summary: 'The request was sent but the result is unclear—verify on the platform; do not double-submit.',
    area: 'onboard',
    keywords: ['SUBMIT_OUTCOME_UNKNOWN', 'pending', 'timeout', 'duplicate submit'],
    blocks: [
      {
        type: 'p',
        text: 'The request reached the platform but no definite success or failure came back (for example network loss or timeout). The platform may or may not have recorded the account.',
      },
      {
        type: 'steps',
        items: [
          'Do not submit or re-enter again yet—you risk duplicate platform records. 「View details」 shows the task ID for this attempt.',
          'Check whether the account already exists on the platform. 「Platform reconciliation」 under 「Account management」 lists current platform accounts.',
          'If it exists: wait for the next web sync (~10 minutes); the system links by email automatically. If it does not: delete the local account in details and onboard again (deleting local data does not remove platform records).',
        ],
      },
    ],
  },
  {
    id: 'faq-connection-in-use',
    group: 'faq',
    title: 'Cannot delete connection: “Still has linked accounts, tasks, or billing”',
    summary: 'Connections with accounts or billing history cannot be deleted—disable instead.',
    area: 'connection',
    keywords: ['CONNECTION_IN_USE', 'delete', 'cannot delete'],
    blocks: [
      {
        type: 'p',
        text: 'This guard prevents orphaning onboarded accounts, submission history, or billing tied to the connection.',
      },
      { type: 'p', text: 'To retire a connection, disable it: 「Edit」, turn off 「Enabled」, save.' },
    ],
  },
  {
    id: 'faq-web-suspended',
    group: 'faq',
    title: '“Web channel suspended: repeated login failures”',
    summary: 'After three failed console logins, web sync pauses—save a valid password to resume.',
    area: 'connection',
    keywords: ['WEB_SUSPENDED', 'WEB_LOGIN_FAILED', 'suspended', 'web login'],
    blocks: [
      {
        type: 'p',
        text: 'After three consecutive failures signing into the supplier console with saved credentials, web sync for that connection pauses to avoid locking the console account. While suspended, status, usage, and billing stop updating and 「Edit platform profile」 is hidden.',
      },
      {
        type: 'p',
        text: 'An admin should open the connection in 「Platform settings」, re-enter the login password and save, or click 「Test login」. Sync resumes after a successful login.',
      },
    ],
  },
  {
    id: 'faq-metrics-not-enabled',
    group: 'faq',
    title: 'Dashboard metrics sync: “Platform not enabled”',
    summary: 'The supplier has not enabled query access—not a fault; onboarding still works.',
    area: 'money',
    keywords: ['PLATFORM_QUERY_DENIED', 'metrics sync', 'not enabled'],
    blocks: [
      {
        type: 'p',
        text: 'The supplier has not granted OpenAPI query access for this connection. This is expected in some setups and does not block onboarding.',
      },
      {
        type: 'p',
        text: 'Status, usage, and spend on the dashboard come from 「Web sync」. If web sync is healthy, those numbers are current.',
      },
    ],
  },
  {
    id: 'faq-usd-amount',
    group: 'faq',
    title: 'Where USD amounts on cards come from',
    summary: 'Amounts display in USD; values come from the server using platform billing settings.',
    area: 'money',
    keywords: ['USD', 'dollar', 'lifetime spend', 'billing', 'spend'],
    blocks: [
      {
        type: 'p',
        text: 'Account cards, the dashboard, and offline billing show amounts in USD as returned by the server, aligned with platform billing.',
      },
      {
        type: 'p',
        text: 'If amounts look wrong, ask an admin to verify the connection in 「Platform settings」 and that web sync is running.',
      },
      { type: 'link', text: 'Platform connection settings', topic: 'connections' },
    ],
  },
  {
    id: 'faq-profile-conflict',
    group: 'faq',
    title: '“Platform profile was just updated—reopen” when editing',
    summary: 'Platform data changed after you opened the dialog—close and open again.',
    area: 'account',
    keywords: ['VERSION_CONFLICT', 'conflict', 'reopen'],
    blocks: [
      {
        type: 'p',
        text: 'While the dialog was open, this account’s platform profile changed (another user edited it, or sync pulled new values). To avoid overwriting their work, the submit was rejected and the platform was not changed.',
      },
      { type: 'p', text: 'Close the dialog, click 「Edit platform profile」 again, and edit from the latest values.' },
    ],
  },
  {
    id: 'faq-login',
    group: 'faq',
    title: 'Cannot sign in, or change password',
    summary: 'Check username and password; admins reset forgotten passwords.',
    area: 'account',
    keywords: ['login', 'password', 'forgot password', 'change password'],
    blocks: [
      {
        type: 'list',
        items: [
          'Check for extra spaces and correct letter case.',
          'After repeated failures, you must wait before trying again; wait time increases each time.',
          'Forgot password: ask an admin to reset it under 「Users & permissions」.',
          'Change your own password: click the key icon next to your name at the bottom left. Other sessions sign out after a password change.',
        ],
      },
    ],
  },
]
