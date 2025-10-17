#!/usr/bin/env python3
"""
analyze-benchmarks.py
Analyzes JSON Lines benchmark logs and generates comparison reports

Usage:
    python3 analyze-benchmarks.py [options]

Options:
    -d, --dir DIRECTORY     Directory containing JSONL logs (default: benchmark-results)
    -o, --output FILE       Output markdown file (default: stdout)
    -f, --format FORMAT     Output format: markdown, csv, json (default: markdown)
    --show-iterations       Show individual iteration details
    --compare-only          Only show comparison tables, skip individual results
    -h, --help             Show this help message

Examples:
    python3 analyze-benchmarks.py
    python3 analyze-benchmarks.py -d results-20251016 -o report.md
    python3 analyze-benchmarks.py -f csv > results.csv
    python3 analyze-benchmarks.py --show-iterations --compare-only
"""

import json
import sys
import argparse
from pathlib import Path
from collections import defaultdict
from typing import Dict, List, Any
import statistics

class BenchmarkAnalyzer:
    def __init__(self, results_dir: str):
        self.results_dir = Path(results_dir)
        self.benchmarks = defaultdict(lambda: defaultdict(list))

    def load_results(self):
        """Load all JSONL files from results directory"""
        if not self.results_dir.exists():
            print(f"Error: Directory {self.results_dir} does not exist", file=sys.stderr)
            sys.exit(1)

        jsonl_files = list(self.results_dir.glob("*.jsonl"))

        if not jsonl_files:
            print(f"Error: No .jsonl files found in {self.results_dir}", file=sys.stderr)
            sys.exit(1)

        print(f"Loading {len(jsonl_files)} benchmark files...", file=sys.stderr)

        for filepath in jsonl_files:
            self._load_file(filepath)

    def _load_file(self, filepath: Path):
        """Load and parse a single JSONL file"""
        # Extract metadata from filename: size-mode-snapshotter.jsonl
        parts = filepath.stem.split('-')
        if len(parts) < 3:
            print(f"Warning: Skipping {filepath.name} - unexpected filename format", file=sys.stderr)
            return

        size = parts[0]
        mode = parts[-2]  # Second to last (before snapshotter)
        snapshotter = parts[-1]

        with open(filepath, 'r') as f:
            operations = []
            for line in f:
                if line.strip():
                    operations.append(json.loads(line))

            if operations:
                self.benchmarks[size][f"{mode}-{snapshotter}"] = operations

    def calculate_stats(self, operations: List[Dict], operation_name: str) -> Dict:
        """Calculate statistics for a specific operation across iterations"""
        durations = [
            op['duration_ms'] for op in operations
            if op['operation'] == operation_name and op['status'] == 'success'
        ]

        if not durations:
            return {'count': 0, 'mean': 0, 'min': 0, 'max': 0, 'stddev': 0}

        return {
            'count': len(durations),
            'mean': statistics.mean(durations),
            'min': min(durations),
            'max': max(durations),
            'stddev': statistics.stdev(durations) if len(durations) > 1 else 0
        }

    def get_operation_stats(self, operations: List[Dict], op_name: str) -> Dict:
        """Get statistics for an operation"""
        return self.calculate_stats(operations, op_name)

    def calculate_total_time(self, operations: List[Dict], mode: str) -> float:
        """Calculate total startup time based on mode"""
        # Group by trace_id to handle multiple iterations
        traces = defaultdict(list)
        for op in operations:
            traces[op['trace_id']].append(op)

        total_times = []
        for trace_id, ops in traces.items():
            if mode == 'cold':
                # Cold: Pull + Create + StartAndWaitForReady
                pull = next((op['duration_ms'] for op in ops if op['operation'] == 'PullImage' and op['status'] == 'success'), 0)
                create = next((op['duration_ms'] for op in ops if op['operation'] == 'CreateContainer' and op['status'] == 'success'), 0)
                ready = next((op['duration_ms'] for op in ops if op['operation'] == 'StartAndWaitForReady' and op['status'] == 'success'), 0)
                total_times.append(pull + create + ready)
            else:
                # Warm: Create + StartAndWaitForReady
                create = next((op['duration_ms'] for op in ops if op['operation'] == 'CreateContainer' and op['status'] == 'success'), 0)
                ready = next((op['duration_ms'] for op in ops if op['operation'] == 'StartAndWaitForReady' and op['status'] == 'success'), 0)
                total_times.append(create + ready)

        return statistics.mean(total_times) if total_times else 0

    def generate_markdown_report(self, show_iterations: bool = False, compare_only: bool = False) -> str:
        """Generate markdown report"""
        lines = []
        lines.append("# Benchmark Results Analysis\n")
        lines.append(f"**Generated from**: `{self.results_dir}`\n")
        lines.append(f"**Number of workload sizes**: {len(self.benchmarks)}\n")

        # Individual results per size
        if not compare_only:
            for size in sorted(self.benchmarks.keys(), key=self._sort_key):
                lines.append(f"\n## Workload Size: {size.upper()}\n")

                for config, operations in sorted(self.benchmarks[size].items()):
                    mode, snapshotter = config.split('-')
                    lines.append(f"\n### {mode.capitalize()} Start - {snapshotter.upper()}\n")

                    # Key operations
                    if mode == 'cold':
                        pull_stats = self.get_operation_stats(operations, 'PullImage')
                        lines.append(f"- **Pull Image**: {pull_stats['mean']:.2f}ms (±{pull_stats['stddev']:.2f}ms, n={pull_stats['count']})")

                    create_stats = self.get_operation_stats(operations, 'CreateContainer')
                    lines.append(f"- **Create Container**: {create_stats['mean']:.2f}ms (±{create_stats['stddev']:.2f}ms, n={create_stats['count']})")

                    ready_stats = self.get_operation_stats(operations, 'StartAndWaitForReady')
                    lines.append(f"- **Start→Ready**: {ready_stats['mean']:.2f}ms (±{ready_stats['stddev']:.2f}ms, n={ready_stats['count']})")

                    remove_stats = self.get_operation_stats(operations, 'RemoveContainer')
                    lines.append(f"- **Remove Container**: {remove_stats['mean']:.2f}ms (±{remove_stats['stddev']:.2f}ms, n={remove_stats['count']})")

                    total = self.calculate_total_time(operations, mode)
                    lines.append(f"- **Total Time**: {total:.2f}ms\n")

        # Comparison tables
        lines.append("\n## Performance Comparison\n")

        for mode in ['cold', 'warm']:
            lines.append(f"\n### {mode.capitalize()} Start Comparison\n")
            lines.append("| Workload Size | Overlayfs (ms) | Stargz (ms) | Speedup | Winner |")
            lines.append("|---------------|----------------|-------------|---------|--------|")

            for size in sorted(self.benchmarks.keys(), key=self._sort_key):
                overlayfs_key = f"{mode}-overlayfs"
                stargz_key = f"{mode}-stargz"

                if overlayfs_key in self.benchmarks[size] and stargz_key in self.benchmarks[size]:
                    overlayfs_time = self.calculate_total_time(self.benchmarks[size][overlayfs_key], mode)
                    stargz_time = self.calculate_total_time(self.benchmarks[size][stargz_key], mode)

                    if stargz_time > 0:
                        speedup = overlayfs_time / stargz_time
                        winner = "**Stargz**" if speedup > 1 else "Overlayfs"
                        lines.append(f"| {size} | {overlayfs_time:.2f} | {stargz_time:.2f} | {speedup:.2f}x | {winner} |")
                    else:
                        lines.append(f"| {size} | {overlayfs_time:.2f} | N/A | N/A | N/A |")

        # Operation breakdown comparison
        lines.append("\n### Operation Breakdown (Cold Start)\n")
        lines.append("| Workload | Snapshotter | Pull (ms) | Create (ms) | Start→Ready (ms) | Total (ms) |")
        lines.append("|----------|-------------|-----------|-------------|-------------------|------------|")

        for size in sorted(self.benchmarks.keys(), key=self._sort_key):
            for snapshotter in ['overlayfs', 'stargz']:
                config_key = f"cold-{snapshotter}"
                if config_key in self.benchmarks[size]:
                    ops = self.benchmarks[size][config_key]
                    pull = self.get_operation_stats(ops, 'PullImage')['mean']
                    create = self.get_operation_stats(ops, 'CreateContainer')['mean']
                    ready = self.get_operation_stats(ops, 'StartAndWaitForReady')['mean']
                    total = self.calculate_total_time(ops, 'cold')

                    lines.append(f"| {size} | {snapshotter} | {pull:.2f} | {create:.2f} | {ready:.2f} | {total:.2f} |")

        return '\n'.join(lines)

    def generate_csv_report(self) -> str:
        """Generate CSV report"""
        lines = []
        lines.append("workload_size,mode,snapshotter,operation,mean_ms,stddev_ms,min_ms,max_ms,count")

        for size in sorted(self.benchmarks.keys(), key=self._sort_key):
            for config, operations in sorted(self.benchmarks[size].items()):
                mode, snapshotter = config.split('-')

                for op_name in ['PullImage', 'CreateContainer', 'StartAndWaitForReady', 'RemoveContainer']:
                    stats = self.get_operation_stats(operations, op_name)
                    if stats['count'] > 0:
                        lines.append(f"{size},{mode},{snapshotter},{op_name},{stats['mean']:.2f},{stats['stddev']:.2f},{stats['min']:.2f},{stats['max']:.2f},{stats['count']}")

        return '\n'.join(lines)

    def generate_json_report(self) -> str:
        """Generate JSON report"""
        report = {}

        for size in self.benchmarks:
            report[size] = {}
            for config, operations in self.benchmarks[size].items():
                mode, snapshotter = config.split('-')

                report[size][config] = {
                    'mode': mode,
                    'snapshotter': snapshotter,
                    'operations': {},
                    'total_time_ms': self.calculate_total_time(operations, mode)
                }

                for op_name in ['PullImage', 'CreateContainer', 'StartAndWaitForReady', 'RemoveContainer']:
                    stats = self.get_operation_stats(operations, op_name)
                    if stats['count'] > 0:
                        report[size][config]['operations'][op_name] = stats

        return json.dumps(report, indent=2)

    def _sort_key(self, size: str) -> int:
        """Extract numeric value for sorting"""
        import re
        match = re.match(r'(\d+)', size)
        return int(match.group(1)) if match else 0

def main():
    parser = argparse.ArgumentParser(
        description='Analyze benchmark results from JSON Lines logs',
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog=__doc__
    )

    parser.add_argument('-d', '--dir', default='benchmark-results',
                        help='Directory containing JSONL logs (default: benchmark-results)')
    parser.add_argument('-o', '--output', help='Output file (default: stdout)')
    parser.add_argument('-f', '--format', choices=['markdown', 'csv', 'json'],
                        default='markdown', help='Output format (default: markdown)')
    parser.add_argument('--show-iterations', action='store_true',
                        help='Show individual iteration details')
    parser.add_argument('--compare-only', action='store_true',
                        help='Only show comparison tables')

    args = parser.parse_args()

    # Analyze benchmarks
    analyzer = BenchmarkAnalyzer(args.dir)
    analyzer.load_results()

    # Generate report
    if args.format == 'markdown':
        report = analyzer.generate_markdown_report(args.show_iterations, args.compare_only)
    elif args.format == 'csv':
        report = analyzer.generate_csv_report()
    elif args.format == 'json':
        report = analyzer.generate_json_report()

    # Output
    if args.output:
        with open(args.output, 'w') as f:
            f.write(report)
        print(f"Report saved to: {args.output}", file=sys.stderr)
    else:
        print(report)

if __name__ == '__main__':
    main()
