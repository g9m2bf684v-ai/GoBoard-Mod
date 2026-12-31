import type { StaffCreatedUser } from "./api/staff"

const formula = /^[=+\-@\t\r]/

function cell(value: string, protectFormula: boolean): string {
  let text = value
  // Excel treats these leading characters as formulas. Prefixing an apostrophe
  // keeps staff-supplied passwords from becoming executable spreadsheet cells.
  if (protectFormula && formula.test(text)) text = `'${text}`
  if (/[",\r\n]/.test(text)) return `"${text.replaceAll('"', '""')}"`
  return text
}

export function usersToCSV(
  users: StaffCreatedUser[],
  header: [string, string],
  protectFormula = true
): string {
  const lines = [header.map((value) => cell(value, protectFormula)).join(",")]
  for (const user of users) {
    lines.push(
      [user.email, user.password]
        .map((value) => cell(value, protectFormula))
        .join(",")
    )
  }
  return `${lines.join("\r\n")}\r\n`
}

export function copyAllUsers(
  users: StaffCreatedUser[],
  header: [string, string]
): string {
  // Card/PIN-style operators paste this directly into a password manager, so
  // never rewrite leading dashes or equals signs here.
  return usersToCSV(users, header, false)
}

export function downloadUsersCSV(
  users: StaffCreatedUser[],
  header: [string, string]
): void {
  const blob = new Blob(["\uFEFF", usersToCSV(users, header)], {
    type: "text/csv;charset=utf-8",
  })
  const link = document.createElement("a")
  link.href = URL.createObjectURL(blob)
  link.download = `staff-users-${new Date().toISOString().slice(0, 10)}.csv`
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
}
