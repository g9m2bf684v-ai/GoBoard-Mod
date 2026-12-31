import { Button } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { t } from "@goboard/shared/lib/i18n"
import { Download } from "lucide-react"

import type { StaffCreatedUser } from "../api/staff"
import { copyAllUsers, downloadUsersCSV } from "../users-csv"

export function CreatedUsersDialog({
  users,
  onClose,
}: {
  users: StaffCreatedUser[]
  onClose: () => void
}) {
  const header: [string, string] = [t("邮箱"), t("密码")]

  return (
    <Modal
      title={
        users.length === 1
          ? t("创建成功")
          : t("已创建 {{count}} 个用户", { count: users.length })
      }
      onClose={onClose}
    >
      <ModalBody className="grid gap-4">
        <p className="text-sm wrap-anywhere text-muted-foreground">
          {t("以下登录信息只显示一次，请立即保存。")}
        </p>
        <ul className="divide-y rounded-lg border">
          {users.map((user) => (
            <li
              key={user.email}
              className="flex min-w-0 items-center gap-2 px-3 py-2"
            >
              <div className="min-w-0 flex-1">
                <p className="text-sm font-medium wrap-anywhere">
                  <bdi>{user.email}</bdi>
                </p>
                <p className="font-mono text-sm break-all text-muted-foreground">
                  {user.password}
                </p>
              </div>
              <CopyButton
                iconOnly={users.length > 1}
                text={`${user.email}\n${user.password}`}
                label={
                  users.length === 1 ? t("复制登录信息") : t("复制")
                }
              />
            </li>
          ))}
        </ul>
        <div className="flex flex-wrap gap-2">
          <CopyButton text={copyAllUsers(users, header)} label={t("复制全部")} />
          <Button
            variant="outline"
            onClick={() => downloadUsersCSV(users, header)}
          >
            <Download />
            {t("导出 CSV")}
          </Button>
        </div>
        <p className="text-xs wrap-anywhere text-muted-foreground">
          {t("CSV 使用 UTF-8 BOM，可直接用 Excel 打开。")}
        </p>
      </ModalBody>
    </Modal>
  )
}
