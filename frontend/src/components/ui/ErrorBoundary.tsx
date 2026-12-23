import { Component, type ErrorInfo, type ReactNode } from 'react'

interface Props {
  children: ReactNode
  resetKey?: string
  title?: string
}

interface State {
  hasError: boolean
  message: string
}

export class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false, message: '' }

  static getDerivedStateFromError(error: Error): State {
    return {
      hasError: true,
      message: error?.message || '页面渲染发生未预期异常',
    }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('[SiteWard ErrorBoundary]', error, info.componentStack)
  }

  componentDidUpdate(prevProps: Props) {
    if (this.state.hasError && prevProps.resetKey !== this.props.resetKey) {
      this.setState({ hasError: false, message: '' })
    }
  }

  private handleReset = () => {
    this.setState({ hasError: false, message: '' })
  }

  render() {
    if (this.state.hasError) {
      return (
        <div
          className="dcim-card p-6 my-4 border space-y-3"
          style={{ borderColor: 'var(--border)' }}
        >
          <div className="text-sm font-semibold text-rose-400">
            {this.props.title || '当前视图发生渲染异常'}
          </div>
          <div
            className="text-xs font-mono break-all px-3 py-2 border"
            style={{
              background: 'var(--surface)',
              borderColor: 'var(--border)',
              color: 'var(--text-2)',
            }}
          >
            {this.state.message}
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={this.handleReset}
              className="sw-btn-primary px-3 py-1.5 text-xs"
            >
              重新加载当前模块
            </button>
            <button
              type="button"
              onClick={() => window.location.reload()}
              className="sw-btn-ghost px-3 py-1.5 text-xs"
            >
              刷新整页
            </button>
          </div>
        </div>
      )
    }
    return this.props.children
  }
}
