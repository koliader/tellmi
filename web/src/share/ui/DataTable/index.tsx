"use client";

import {
  ColumnDef,
  RowData,
  columnFilteringFeature,
  createFilteredRowModel,
  createPaginatedRowModel,
  createSortedRowModel,
  filterFn_includesString,
  rowPaginationFeature,
  rowSortingFeature,
  tableFeatures,
  useTable,
} from "@tanstack/react-table";
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronLeft,
  ChevronRight,
} from "lucide-react";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

/**
 * Orders booleans as false < true.
 *
 * The built-in `auto` sorter does not handle booleans, so a column like
 * "Blocked" needs this to be sortable in a meaningful order rather than
 * falling back to an unstable comparison.
 */
const booleanOrder = (a: unknown, b: unknown) =>
  Number(Boolean(a)) - Number(Boolean(b));

/** Shared feature set: sorting, column filtering, pagination. */
export const dataTableFeatures = tableFeatures({
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
  columnFilteringFeature,
  filteredRowModel: createFilteredRowModel(),
  rowPaginationFeature,
  paginatedRowModel: createPaginatedRowModel(),
  filterFns: {
    includesString: filterFn_includesString,
  },
  sortFns: {
    booleanOrder,
  },
});

type TFeatures = typeof dataTableFeatures;

interface DataTableProps<TData extends RowData> {
  columns: ColumnDef<TFeatures, TData, unknown>[];
  data: TData[];
  /** Column id (accessorKey) to render a client-side search input for. */
  searchColumn?: string;
  /** Rows per page. Defaults to 5. */
  pageSize?: number;
}

export function DataTable<TData extends RowData>({
  columns,
  data,
  searchColumn,
  pageSize = 5,
}: DataTableProps<TData>) {
  const table = useTable({
    features: dataTableFeatures,
    columns,
    data,
    initialState: {
      pagination: { pageIndex: 0, pageSize },
    },
  });

  const rows = table.getRowModel().rows;
  const pageCount = table.getPageCount();
  const currentPage = table.state.pagination.pageIndex;

  return (
    <div className="flex w-full flex-col gap-3">
      {pageCount > 1 ? (
        <div className="flex items-center justify-between">
          <p className="text-sm text-muted-foreground">
            Page {currentPage + 1} of {pageCount}
          </p>
          <div className="flex items-center gap-1">
            <Button
              variant="ghost"
              size="icon-sm"
              onClick={() => table.previousPage()}
              disabled={!table.getCanPreviousPage()}
              className="cursor-pointer"
              aria-label="Previous page"
            >
              <ChevronLeft className="size-4" />
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              onClick={() => table.nextPage()}
              disabled={!table.getCanNextPage()}
              className="cursor-pointer"
              aria-label="Next page"
            >
              <ChevronRight className="size-4" />
            </Button>
          </div>
        </div>
      ) : null}

      {searchColumn ? (
        <Input
          placeholder="Search..."
          value={(table.getColumn(searchColumn)?.getFilterValue() as string) ?? ""}
          onChange={(event) =>
            table.getColumn(searchColumn)?.setFilterValue(event.target.value)
          }
          className="max-w-xs"
        />
      ) : null}

      {/*
        The table keeps its full column set on narrow screens and scrolls
        sideways, so sorting, search and the row actions stay reachable
        instead of collapsing into a separate mobile layout.
      */}
      <div className="w-full overflow-x-auto rounded-md border">
        <Table className="min-w-[34rem]">
          <TableHeader>
            {table.getHeaderGroups().map((headerGroup) => (
              <TableRow key={headerGroup.id}>
                {headerGroup.headers.map((header) => {
                  const canSort = header.column.getCanSort();
                  const sorted = header.column.getIsSorted();
                  return (
                    <TableHead
                      key={header.id}
                      onClick={
                        canSort
                          ? header.column.getToggleSortingHandler()
                          : undefined
                      }
                      className={canSort ? "cursor-pointer select-none" : undefined}
                    >
                      {header.isPlaceholder ? null : (
                        <span className="inline-flex items-center gap-1.5">
                          <table.FlexRender header={header} />
                          {canSort ? (
                            sorted === "asc" ? (
                              <ArrowUp className="size-3.5" />
                            ) : sorted === "desc" ? (
                              <ArrowDown className="size-3.5" />
                            ) : (
                              <ArrowUpDown className="size-3.5 text-muted-foreground" />
                            )
                          ) : null}
                        </span>
                      )}
                    </TableHead>
                  );
                })}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {rows.length ? (
              /*
                Keyed by page as well as by row, so turning the page remounts
                every row. Without the page in the key, a row that happens to
                appear on both pages would survive the change and the table
                would replace only some of its rows -- which reads as the table
                having failed to paginate rather than as having paginated.

                `fade-swap` is opacity only, deliberately. A transform on a
                `tr` makes the browser rebuild the table's layout around a
                moving row; the whole job here is to mark the swap, and opacity
                is enough to do it.
              */
              rows.map((row) => (
                <TableRow
                  key={`${currentPage}-${row.id}`}
                  className="fade-swap"
                >
                  {row.getAllCells().map((cell) => (
                    <TableCell key={cell.id}>
                      <table.FlexRender cell={cell} />
                    </TableCell>
                  ))}
                </TableRow>
              ))
            ) : (
              <TableRow className="fade-swap">
                <TableCell
                  colSpan={columns.length}
                  className="h-24 text-center text-muted-foreground"
                >
                  No results.
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
    </div>
  );
}