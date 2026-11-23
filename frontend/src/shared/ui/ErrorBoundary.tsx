import { Component, type ContextType, type ReactNode } from 'react';
import { RenderErrorReporter } from './render-error-reporter';
import { Button } from './Button';
import { StateNotice } from './StateNotice';

type Props = {
  children: ReactNode;
  block?: string;
  screen?: string;
  resetKey?: string;
};

export class ErrorBoundary extends Component<Props, { failed: boolean }> {
  static contextType = RenderErrorReporter;
  declare context: ContextType<typeof RenderErrorReporter>;

  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidCatch(error: Error) {
    this.context(error, this.props.block, this.props.screen);
  }

  componentDidUpdate(previous: Props) {
    if (this.state.failed && previous.resetKey !== this.props.resetKey) {
      this.setState({ failed: false });
    }
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <StateNotice error>
        <p>Esta parte da tela falhou ao desenhar. O resto continua.</p>
        <Button onClick={() => this.setState({ failed: false })}>
          Tentar de novo
        </Button>
      </StateNotice>
    );
  }
}
