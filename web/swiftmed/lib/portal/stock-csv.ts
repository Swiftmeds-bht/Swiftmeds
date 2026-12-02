// Helpers for the stock CSV upload (SCRUM-70). The Stock Sync service does the
// real row validation; these checks only catch files it would refuse outright,
// so the pharmacist gets an answer without a round trip.
import type { StockLevel, SyncJob } from "./api";

/** Matches services/stock-sync/internal/domain.MaxCSVBytes. */
export const MAX_CSV_BYTES = 1 << 20;

export const CSV_HEADER = "product_id,quantity,price_chhertum";

interface FileLike {
  name: string;
  size: number;
}

/** Returns why the file cannot be uploaded, or undefined when it can. */
export function csvFileProblem(file: FileLike | null | undefined): string | undefined {
  if (!file || !file.name) return "Choose a CSV file to upload.";
  if (!/\.csv$/i.test(file.name)) return "The file must be a .csv file.";
  if (file.size === 0) return "The file is empty.";
  if (file.size > MAX_CSV_BYTES) return "The file is larger than 1 MB.";
  return undefined;
}

function csvField(value: string): string {
  return /[",\r\n]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value;
}

/**
 * Builds the downloadable template. With the pharmacy's current stock it is
 * pre-filled, so the pharmacist only has to change the quantities. Prices are
 * left blank, which Stock Sync treats as "keep the current price".
 */
export function csvTemplate(stock: StockLevel[] = [], names: ReadonlyMap<string, string> = new Map()): string {
  const rows = stock.map((item) =>
    [csvField(item.productId), String(item.quantityOnHand ?? 0), "", csvField(names.get(item.productId) ?? "")].join(","),
  );
  return [TEMPLATE_HEADER, ...rows].join("\r\n") + "\r\n";
}

/** The template's header: the import's columns plus "medicine", a name for people that Stock Sync ignores (SCRUM-167). */
export const TEMPLATE_HEADER = `${CSV_HEADER},medicine`;

/**
 * A rejected row's product ID and reason. Stock Sync sometimes puts the ID
 * at the start of the reason ("<id>: unknown product_id") instead of in its
 * own field; the report shows it in the Product ID column either way.
 */
export function rowErrorParts(row: { productId?: string; message?: string }): { productId?: string; reason: string } {
  const message = row.message ?? "Rejected";
  if (row.productId) return { productId: row.productId, reason: message };
  const match = /^([0-9a-fA-F-]{8,}):\s*(.+)$/.exec(message);
  return match ? { productId: match[1], reason: match[2] } : { reason: message };
}

export interface JobSummary {
  label: string;
  tone: "success" | "warning" | "error" | "info";
}

export function jobSummary(job: Pick<SyncJob, "status" | "rowsApplied" | "rowsRejected" | "rowsTotal">): JobSummary {
  const applied = job.rowsApplied ?? 0;
  const rejected = job.rowsRejected ?? 0;

  switch (job.status) {
    case "SYNC_JOB_STATUS_COMPLETED":
      return { label: `All ${applied} rows were imported.`, tone: "success" };
    case "SYNC_JOB_STATUS_PARTIAL":
      return {
        label: `${applied} rows were imported and ${rejected} were rejected. Fix the rejected rows and upload them again.`,
        tone: "warning",
      };
    case "SYNC_JOB_STATUS_FAILED":
      return { label: "No rows were imported. See the reasons below.", tone: "error" };
    case "SYNC_JOB_STATUS_PROCESSING":
      return { label: "The file is still being processed. Refresh this page in a moment.", tone: "info" };
    default:
      return { label: "The import finished with an unknown status.", tone: "info" };
  }
}
